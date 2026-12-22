package job

import (
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/reseller"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
)

// ResellerJob counts reseller usage and switches clients off when the reseller
// runs out of quota or time, is disabled, and back on after a renewal.
type ResellerJob struct {
	clientService  service.ClientService
	inboundService service.InboundService
	xrayService    service.XrayService
}

// NewResellerJob creates the job.
func NewResellerJob() *ResellerJob {
	return new(ResellerJob)
}

// Run does one round.
func (j *ResellerJob) Run() {
	reseller.Lock.Lock()
	defer reseller.Lock.Unlock()
	if err := reseller.Settle(); err != nil {
		logger.Warning("reseller usage:", err)
		return
	}
	disable, enable, err := reseller.Plan(time.Now())
	if err != nil {
		logger.Warning("reseller plan:", err)
		return
	}
	// Marked before switching off, so a half-done round can still be undone.
	if err := reseller.MarkSuspended(disable, true); err != nil {
		logger.Warning("reseller suspend:", err)
		return
	}
	j.set(disable, false)
	if j.set(enable, true) {
		if err := reseller.MarkSuspended(enable, false); err != nil {
			logger.Warning("reseller resume:", err)
		}
	}
}

func (j *ResellerJob) set(emails []string, enable bool) bool {
	ok := len(emails) > 0
	for _, email := range emails {
		_, needRestart, err := j.clientService.SetClientEnableByEmail(&j.inboundService, email, enable)
		if needRestart {
			j.xrayService.SetToNeedRestart()
		}
		if err != nil {
			logger.Warning("reseller switch clients:", err)
			ok = false
		}
	}
	return ok
}
