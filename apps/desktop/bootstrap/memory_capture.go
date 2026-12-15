package bootstrap

import (
	"context"
	"slices"
	"time"

	"arion.local/core/application"
	"arion.local/core/contracts"
	"arion.local/core/domain"
	"arion.local/core/domain/ports"
	"arion.local/desktop/ui/shared/runtime"
)

func (a *App) memoryDictationCommitted(target contracts.TargetSnapshot, text string) {
	if a.portal == nil {
		return
	}
	epoch := a.portal.captureEpoch.Load()
	if !a.preferences().Memory.SourceOn(application.MemorySourceDictation) {
		return
	}
	at := time.Now()
	a.post(func() {
		if epoch != a.portal.captureEpoch.Load() {
			return
		}
		a.captureMemory(application.CaptureEvent{
			Reason: application.CaptureDictationCommitted, SecureField: target.Sensitive,
			Evidence: domain.Evidence{SourceKind: domain.EvidenceDictation, CapturedAt: at,
				AppID: target.Application, AppName: target.ApplicationName, URLHost: target.Site, Text: text},
		})
	})
}

func (a *App) captureMemory(event application.CaptureEvent) bool {
	m := a.portal
	prefs := a.state.Preferences
	source := runtime.MemorySource(event.Evidence.SourceKind)
	if m == nil || m.capture == nil || a.state.Memory.Store.Deleting || !prefs.Memory.SourceOn(source) ||
		(source == runtime.MemorySourceClipboard && !prefs.Clipboard.Enabled) {
		return false
	}
	if event.Evidence.AppID == "" && len(prefs.Memory.ExcludedApps) != 0 {
		a.recordMemoryFailure("capture", source, "", memoryFailure(runtime.MemoryCodeExcluded))
		return false
	}
	ctx := m.sourceWork[source].ctx
	targets := a.memoryCaptureTargets(event.Evidence.SourceKind)
	go a.writeMemoryCapture(ctx, prefs.Memory, event, targets)
	return true
}

func (a *App) memoryCaptureTargets(source domain.EvidenceSourceKind) []ports.MemoryTarget {
	var targets []ports.MemoryTarget
	for _, dest := range a.memoryDestinations() {
		if slices.Contains(dest.Policy.AllowedSources, source) {
			targets = append(targets, dest.Target)
		}
	}
	return targets
}

func (a *App) writeMemoryCapture(ctx context.Context, prefs application.MemoryPreferences, event application.CaptureEvent, targets []ports.MemoryTarget) {
	m := a.portal
	source := runtime.MemorySource(event.Evidence.SourceKind)
	count, err := m.capture.Capture(ctx, prefs, event, targets)
	code := a.recordMemoryFailure("capture", source, "", err)
	a.post(func() {
		if ctx.Err() != nil {
			if count > 0 {
				a.memoryEvidenceChanged()
			}
			return
		}
		status := a.state.Memory.Source(source)
		if err == nil || code != "" {
			status.Failure = memoryStoreCode(code)
			a.projectMemorySource(status)
		}
		if count > 0 {
			if source == runtime.MemorySourceDictation && event.Evidence.AppID != "" {
				m.scope = ports.MemoryScope{AppID: event.Evidence.AppID, Host: event.Evidence.URLHost}
			}
			a.memoryEvidenceChanged()
		}
	})
}

func (a *App) memoryEvidenceChanged() {
	a.refreshMemoryCounts()
	a.scheduleMemoryDelivery()
	a.scheduleMemorySuggestions()
}

// memoryClipboardRecorded runs after a successful history mutation. History
// decides which revisions and representations can reach this point.
func (a *App) memoryClipboardRecorded(payload domain.ClipPayload, at time.Time, target contracts.TargetSnapshot, known bool, epoch uint64) {
	if a.portal == nil || epoch != a.portal.clipboardEpoch || payload.Kind != domain.ClipText ||
		(!known && len(a.state.Preferences.Memory.ExcludedApps) != 0) {
		return
	}
	a.captureMemory(application.CaptureEvent{
		Reason: application.CaptureClipboardTextRecorded, SecureField: target.Sensitive,
		Evidence: domain.Evidence{SourceKind: domain.EvidenceClipboard, CapturedAt: at,
			AppID: target.Application, AppName: target.ApplicationName, URLHost: target.Site, Text: payload.Text},
	})
}

func (a *App) saveSelectionToMemory() error {
	offer, ok := a.currentSelection()
	if !ok {
		a.recordMemoryFailure("capture", runtime.MemorySourceSelection, "", memoryFailure(runtime.MemoryCodeUnreadable))
		return application.ErrSelectionEmpty
	}
	reading, err := a.readActionSelection()
	if err != nil {
		if domain.CodeOf(err) == domain.CodeSecureFieldBlocked {
			a.recordMemoryFailure("capture", runtime.MemorySourceSelection, "", memoryFailure(runtime.MemoryCodeSecureInput))
		} else {
			a.recordMemoryFailure("capture", runtime.MemorySourceSelection, "", err)
		}
		return err
	}
	if reading.Text != offer.Text || (offer.Source.App != "" && a.platform.SelectionSource() != offer.Source) {
		err := domain.Fail(domain.CodeTargetChanged, "selection changed")
		a.recordMemoryFailure("capture", runtime.MemorySourceSelection, "", memoryFailure(runtime.MemoryCodeUnreadable))
		return err
	}
	source := offer.Source
	own := false
	if reader, ok := a.targets.(interface {
		MemorySelectionTarget() (app, name string, own bool)
	}); ok {
		source.App, source.AppName, own = reader.MemorySelectionTarget()
	}
	prefs := a.state.Preferences.Memory
	if own || slices.Contains(prefs.ExcludedApps, source.App) || (source.App == "" && len(prefs.ExcludedApps) != 0) {
		err := memoryFailure(runtime.MemoryCodeExcluded)
		a.recordMemoryFailure("capture", runtime.MemorySourceSelection, "", err)
		return err
	}
	if !a.captureMemory(application.CaptureEvent{
		Reason: application.CaptureSelectionSaved,
		Evidence: domain.Evidence{SourceKind: domain.EvidenceSelection, CapturedAt: time.Now(), AppID: source.App,
			AppName: source.AppName, URLHost: source.Site, Text: offer.Text},
	}) {
		err := memoryFailure(runtime.MemoryCodeOff)
		if failure := a.state.Memory.Store.Failure; failure != "" {
			err = memoryFailure(failure)
		}
		a.recordMemoryFailure("capture", runtime.MemorySourceSelection, "", err)
		return err
	}
	a.dismissMemorySelection()
	return nil
}
