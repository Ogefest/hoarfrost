package archive

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/ogefest/hoarfrost/internal/cdxj"
	"github.com/ogefest/hoarfrost/internal/epoch"
	"github.com/ogefest/hoarfrost/internal/recorder"
	"github.com/ogefest/hoarfrost/internal/storage"
)

// IndexKey returns the key of the CDXJ index stored next to an incoming
// WARC file, so that open weeks are readable by standard tools.
func IndexKey(warcKey string) string {
	return strings.TrimSuffix(warcKey, ".warc.gz") + ".cdxj"
}

// WriteCaptureIndex stores the CDXJ index of a capture next to its WARC
// file, stored under key.
func (a *Archive) WriteCaptureIndex(ctx context.Context, cf recorder.CaptureFile, key string) error {
	var b bytes.Buffer
	if err := cdxj.Write(&b, cf.CDXJ()); err != nil {
		return err
	}
	return storage.PutBytes(ctx, a.Storage, IndexKey(key), b.Bytes())
}

// WriteMissingIndexes writes the CDXJ index of incoming WARC files of open
// epochs that have none (captures stored before indexes were written).
func (a *Archive) WriteMissingIndexes(ctx context.Context) (int, error) {
	cats, err := a.Catalogs(ctx)
	if err != nil {
		return 0, err
	}
	sealed := map[epoch.ID]bool{}
	for _, c := range cats {
		sealed[c.Epoch] = true
	}
	eps, err := a.IncomingEpochs(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, ep := range eps {
		if sealed[ep] {
			continue
		}
		m, err := a.writeMissingIndexes(ctx, ep)
		n += m
		if err != nil {
			if ctx.Err() != nil {
				return n, err
			}
			// A week that cannot be listed does not hold up the others.
			errs = append(errs, fmt.Errorf("archive: capture indexes of %s: %w", ep, err))
		}
	}
	return n, errors.Join(errs...)
}

func (a *Archive) writeMissingIndexes(ctx context.Context, ep epoch.ID) (int, error) {
	objs, err := a.listIncoming(ctx, ep)
	if err != nil {
		return 0, err
	}
	have := map[string]bool{}
	for _, o := range objs {
		have[o.Key] = true
	}
	n := 0
	for _, o := range objs {
		if !strings.HasSuffix(o.Key, ".warc.gz") || have[IndexKey(o.Key)] {
			continue
		}
		if err := ctx.Err(); err != nil {
			return n, err
		}
		r, err := a.Storage.Open(ctx, o.Key)
		if err != nil {
			return n, err
		}
		cf, err := recorder.Scan(bufio.NewReaderSize(io.NewSectionReader(r, 0, r.Size()), 1<<20), path.Base(o.Key), ep)
		r.Close()
		if err != nil {
			return n, fmt.Errorf("archive: scan %s: %w", o.Key, err)
		}
		if err := a.WriteCaptureIndex(ctx, cf, o.Key); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
