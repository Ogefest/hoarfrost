package archive

import (
	"context"
	"fmt"
	"time"

	"github.com/ogefest/hoarfrost/internal/epoch"
	"github.com/ogefest/hoarfrost/internal/storage"
)

// listIncoming lists the capture files of a week (WARC and CDXJ): those
// directly in the week's directory (weeks before the daily directories)
// and those of each daily directory (see epoch.IncomingKey), one listing
// per day, so that no single listing covers the files of the whole week.
// The listing gives up after IncomingListTimeout.
func (a *Archive) listIncoming(ctx context.Context, ep epoch.ID) ([]storage.Object, error) {
	timeout := a.IncomingListTimeout
	if timeout <= 0 {
		timeout = DefaultIncomingListTimeout
	}
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := a.Now()
	fail := func(err error) error {
		if parent.Err() == nil && ctx.Err() != nil {
			return fmt.Errorf("archive: listing incoming files of %s gave up after %s: %w", ep, timeout, err)
		}
		return err
	}
	out, days, err := storage.ListShallow(ctx, a.Storage, ep.IncomingPrefix())
	if err != nil {
		return nil, fail(err)
	}
	for _, d := range days {
		t := a.Now()
		objs, err := a.Storage.List(ctx, d)
		if err != nil {
			return nil, fail(err)
		}
		a.Log.Debug("incoming day listed", "prefix", d, "objects", len(objs), "took", a.Now().Sub(t).Round(time.Millisecond))
		out = append(out, objs...)
	}
	a.Log.Info("incoming files listed", "epoch", ep, "objects", len(out), "days", len(days), "took", a.Now().Sub(start).Round(time.Millisecond))
	return out, nil
}
