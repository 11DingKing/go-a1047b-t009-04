package service

import (
	"errors"
	"testing"

	"github.com/ejinagrid/ejinagrid/internal/domain"
)

// TestVerifySyncRejectsOutOfBandDeltasEitherDirection feeds the synchronizer
// measurements that miss the acceptance band on the low side. A lagging phase or
// a low local voltage is just as unacceptable as a leading phase or a high
// voltage: verification must fail, a fault code must be recorded, the upper grid
// must be notified, the backup tie-line must take over and the breaker must stay
// open.
func TestVerifySyncRejectsOutOfBandDeltasEitherDirection(t *testing.T) {
	d, _ := newTestDispatch(t)

	cases := []struct {
		name      string
		m         domain.SyncMeasurement
		wantFault string
	}{
		{
			name: "phase lagging 9 degrees",
			m: domain.SyncMeasurement{
				GridVoltageVolts: 400, LocalVoltageVolts: 400,
				GridFrequencyHz: 50, LocalFrequencyHz: 50,
				PhaseDeltaDeg: -9,
			},
			wantFault: "SYNC_PHASE_OUT_OF_BAND",
		},
		{
			name: "local voltage 10V low",
			m: domain.SyncMeasurement{
				GridVoltageVolts: 400, LocalVoltageVolts: 390,
				GridFrequencyHz: 50, LocalFrequencyHz: 50,
				PhaseDeltaDeg: 1,
			},
			wantFault: "SYNC_VOLTAGE_OUT_OF_BAND",
		},
		{
			name: "local frequency 0.5Hz low",
			m: domain.SyncMeasurement{
				GridVoltageVolts: 400, LocalVoltageVolts: 400,
				GridFrequencyHz: 50, LocalFrequencyHz: 49.5,
				PhaseDeltaDeg: 1,
			},
			wantFault: "SYNC_FREQ_OUT_OF_BAND",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g, err := d.InitiateGridSync("", domain.DefaultSyncThresholds)
			if err != nil {
				t.Fatalf("initiate: %v", err)
			}
			if _, err := d.BeginSyncing(g.ID); err != nil {
				t.Fatalf("begin syncing: %v", err)
			}
			if _, err := d.VerifySync(g.ID, c.m); err == nil {
				t.Fatalf("measurement outside the acceptance band must fail verification: %+v", c.m)
			}
			got, err := d.GridSync(g.ID)
			if err != nil {
				t.Fatalf("load grid sync: %v", err)
			}
			if got.State != domain.GridSyncFailed {
				t.Fatalf("state = %s, want sync_failed", got.State)
			}
			if got.FaultCode != c.wantFault {
				t.Errorf("fault code = %q, want %q", got.FaultCode, c.wantFault)
			}
			if !got.UpperGridNotified {
				t.Error("upper grid must be notified on a failed synchronizer check")
			}
			if !got.BackupTieLine {
				t.Error("the system must fall back to the backup tie-line")
			}
			if _, err := d.ConnectGrid(g.ID); !errors.Is(err, domain.ErrSyncNotVerified) {
				t.Errorf("connect after failed verification: err = %v, want ErrSyncNotVerified", err)
			}
			if after, _ := d.GridSync(g.ID); after.State == domain.GridSyncConnected {
				t.Error("breaker must stay open after a failed synchronizer check")
			}
		})
	}
}
