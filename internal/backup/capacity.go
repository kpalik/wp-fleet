package backup

import "errors"

// Capacity is a fresh snapshot for a single job. Free byte counts must be
// capped by the remaining hosting quota, if any. Estimate includes SQL,
// tar headers and a margin without assuming any compression benefit.
type Capacity struct {
	SourceFree, SourceReserve, SourceTemporary    uint64
	DestinationFree, DestinationReserve, Estimate uint64
}

func (c Capacity) Check() error {
	if c.SourceFree <= c.SourceReserve || c.SourceTemporary > c.SourceFree-c.SourceReserve {
		return errors.New("source capacity insufficient")
	}
	if c.Estimate == 0 || c.DestinationFree <= c.DestinationReserve || c.Estimate > c.DestinationFree-c.DestinationReserve {
		return errors.New("destination capacity insufficient")
	}
	return nil
}
