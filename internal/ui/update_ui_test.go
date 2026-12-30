package ui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cycocyco/darner-dina/internal/core"
)

func TestUpdateStateMachineAndSidebarEntry(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.tt.Frame()
	if f.tt.HasText("检查到更新") {
		t.Fatalf("update entry shown before any check: %v", f.tt.Texts())
	}

	var checkedState updateState
	var sawDeadline bool
	var installState updateState
	var sawProgress bool
	relaunched := 0
	f.app.opts.CheckUpdate = func(ctx context.Context) (core.UpdateInfo, bool) {
		checkedState = f.app.updateState
		_, sawDeadline = ctx.Deadline()
		return core.UpdateInfo{Version: "0.2.1"}, true
	}
	f.app.opts.InstallUpdate = func(ctx context.Context, progress func(done, total int64)) error {
		installState = f.app.updateState
		progress(250, 1000)
		if f.app.updateState != updateDownloading {
			t.Errorf("state during progress = %s, want downloading", f.app.updateState)
		}
		if f.app.updatePct.Peek() != 250 {
			t.Errorf("progress = %d, want 250", f.app.updatePct.Peek())
		}
		progress(500, 1000)
		sawProgress = true
		return nil
	}
	f.app.opts.Relaunch = func() { relaunched++ }

	f.app.StartSilentUpdateCheck()
	f.tt.Frame()
	if checkedState != updateChecking {
		t.Errorf("state during check = %s, want checking", checkedState)
	}
	if !sawDeadline {
		t.Error("update check context has no deadline")
	}
	if f.app.updateState != updateAvailable {
		t.Fatalf("state after check = %s, want available", f.app.updateState)
	}
	if f.app.updateVersion != "v0.2.1" {
		t.Errorf("update version = %q, want v0.2.1", f.app.updateVersion)
	}
	if !f.tt.HasText("检查到更新 v0.2.1") {
		t.Errorf("sidebar update entry missing: %v", f.tt.Texts())
	}

	f.click("检查到更新 v0.2.1")
	if installState != updateDownloading {
		t.Errorf("state during install = %s, want downloading", installState)
	}
	if !sawProgress {
		t.Error("install progress callback was not used")
	}
	// Nothing else is busy, so the completed update restarts automatically.
	if relaunched != 1 {
		t.Errorf("relaunch count = %d, want 1", relaunched)
	}
	if f.app.updateState != updateRestarting {
		t.Errorf("final state = %s, want restarting", f.app.updateState)
	}
	if !f.tt.HasText("检查到更新 v0.2.1") || !f.tt.HasText("正在重启更新") {
		t.Errorf("restarting sidebar entry missing: %v", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestUpdateCheckFailureIsSilent(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.app.setMessage("原有消息")
	f.app.opts.CheckUpdate = func(ctx context.Context) (core.UpdateInfo, bool) {
		return core.UpdateInfo{}, false
	}
	f.app.opts.Relaunch = func() { t.Fatal("relaunch on failed check") }

	f.app.StartSilentUpdateCheck()
	f.tt.Frame()
	if f.app.updateState != updateIdle {
		t.Errorf("state after failed check = %s, want idle", f.app.updateState)
	}
	if f.app.updateVersion != "" {
		t.Errorf("version after failed check = %q", f.app.updateVersion)
	}
	if f.tt.HasText("检查到更新") {
		t.Errorf("failed check was not silent: %v", f.tt.Texts())
	}
	if got := f.app.message(); got != "原有消息" {
		t.Errorf("message changed on silent failure: %q", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestUpdateCheckTimeoutIsSilent(t *testing.T) {
	old := updateCheckTimeout
	updateCheckTimeout = 30 * time.Millisecond
	defer func() { updateCheckTimeout = old }()

	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.app.opts.CheckUpdate = func(ctx context.Context) (core.UpdateInfo, bool) {
		<-ctx.Done()
		return core.UpdateInfo{}, false
	}
	start := time.Now()
	f.app.StartSilentUpdateCheck()
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("check timeout took %v, want bounded by 30ms", elapsed)
	}
	f.tt.Frame()
	if f.app.updateState != updateIdle {
		t.Errorf("state after timeout = %s, want idle", f.app.updateState)
	}
	if f.tt.HasText("检查到更新") {
		t.Errorf("timed-out check showed sidebar entry: %v", f.tt.Texts())
	}
}

func TestUpdateManualCheckAboutCard(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("关于")
	f.tt.Frame()
	for _, text := range []string{"软件更新", "当前版本", launcherVersion, "检查更新", "尚未检查更新"} {
		if !f.tt.HasText(text) {
			t.Errorf("about update card missing %q: %v", text, f.tt.Texts())
		}
	}

	// A manual check that cannot reach the server says so honestly.
	f.app.opts.CheckUpdate = func(ctx context.Context) (core.UpdateInfo, bool) {
		return core.UpdateInfo{}, false
	}
	f.click("检查更新")
	if f.app.updateState != updateUnreachable {
		t.Errorf("state after manual failure = %s, want unreachable", f.app.updateState)
	}
	if !f.tt.HasText("无法连接更新服务器") {
		t.Errorf("unreachable feedback missing: %v", f.tt.Texts())
	}
	// A manual check that reaches the server and finds nothing newer
	// reports the current version is the latest.
	f.app.opts.CheckUpdateDetailed = func(ctx context.Context) (core.UpdateInfo, core.UpdateCheckStatus) {
		return core.UpdateInfo{}, core.UpdateLatest
	}
	f.click("检查更新")
	if f.app.updateState != updateLatest {
		t.Errorf("state after manual latest = %s, want latest", f.app.updateState)
	}
	if !f.tt.HasText("当前版本已是最新") {
		t.Errorf("latest feedback missing: %v", f.tt.Texts())
	}
	f.app.opts.CheckUpdateDetailed = nil

	// A manual check that finds an update shows both the About card and the
	// sidebar entry.
	f.app.opts.CheckUpdate = func(ctx context.Context) (core.UpdateInfo, bool) {
		return core.UpdateInfo{Version: "0.2.1"}, true
	}
	f.click("检查更新")
	if f.app.updateState != updateAvailable {
		t.Errorf("state after manual check = %s, want available", f.app.updateState)
	}
	if !f.tt.HasText("发现新版本 v0.2.1") || !f.tt.HasText("下载更新") {
		t.Errorf("about update available UI missing: %v", f.tt.Texts())
	}
	if !f.tt.HasText("检查到更新 v0.2.1") {
		t.Errorf("sidebar entry missing after manual check: %v", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestUpdateWaitsForIdleThenAutoRestarts(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	relaunched := 0
	f.app.opts.CheckUpdate = func(ctx context.Context) (core.UpdateInfo, bool) {
		return core.UpdateInfo{Version: "0.2.1"}, true
	}
	f.app.opts.InstallUpdate = func(ctx context.Context, progress func(done, total int64)) error {
		progress(1000, 1000)
		return nil
	}
	f.app.opts.Relaunch = func() { relaunched++ }

	f.app.StartSilentUpdateCheck()
	f.app.setRunningForTest(true)
	f.tt.Frame()
	f.click("检查到更新 v0.2.1")
	if f.app.updateState != updateReady {
		t.Fatalf("state while game running = %s, want ready", f.app.updateState)
	}
	if relaunched != 0 {
		t.Fatalf("auto relaunch happened while game running")
	}
	if !f.tt.HasText("更新已就绪") {
		t.Errorf("ready sidebar text missing: %v", f.tt.Texts())
	}

	// Exiting the game clears the busy state and triggers the automatic restart.
	f.app.setRunningForTest(false)
	f.tt.Frame()
	if relaunched != 1 {
		t.Errorf("relaunch count after game exit = %d, want 1", relaunched)
	}
	if f.app.updateState != updateRestarting {
		t.Errorf("state after auto restart = %s, want restarting", f.app.updateState)
	}
}

func TestUpdateManualRestartWhenBusy(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	relaunched := 0
	f.app.opts.CheckUpdate = func(ctx context.Context) (core.UpdateInfo, bool) {
		return core.UpdateInfo{Version: "0.2.1"}, true
	}
	f.app.opts.InstallUpdate = func(ctx context.Context, progress func(done, total int64)) error {
		progress(500, 1000)
		return nil
	}
	f.app.opts.Relaunch = func() { relaunched++ }

	// A move task counts as busy too.
	f.app.moveBusy = true
	f.app.StartSilentUpdateCheck()
	f.tt.Frame()
	f.click("检查到更新 v0.2.1")
	if f.app.updateState != updateReady || relaunched != 0 {
		t.Fatalf("ready while moving = state %s relaunch %d", f.app.updateState, relaunched)
	}
	// Clicking the ready entry restarts immediately, even while busy.
	f.click("检查到更新 v0.2.1")
	if relaunched != 1 || f.app.updateState != updateRestarting {
		t.Errorf("manual restart while busy = relaunch %d state %s", relaunched, f.app.updateState)
	}
}

func TestUpdateAutoRestartAfterMoveFinishes(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	relaunched := 0
	f.app.opts.CheckUpdate = func(ctx context.Context) (core.UpdateInfo, bool) {
		return core.UpdateInfo{Version: "0.2.1"}, true
	}
	f.app.opts.InstallUpdate = func(ctx context.Context, progress func(done, total int64)) error {
		return nil
	}
	f.app.opts.Relaunch = func() { relaunched++ }

	f.app.moveBusy = true
	f.app.StartSilentUpdateCheck()
	f.tt.Frame()
	f.click("检查到更新 v0.2.1")
	if f.app.updateState != updateReady || relaunched != 0 {
		t.Fatalf("ready while moving = state %s relaunch %d", f.app.updateState, relaunched)
	}
	f.app.moveBusy = false
	f.app.bump()
	if relaunched != 1 || f.app.updateState != updateRestarting {
		t.Errorf("auto restart after move = relaunch %d state %s", relaunched, f.app.updateState)
	}
}

func TestUpdateSidebarStatesAndProgress(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.app.updateVersion = "v0.2.1"

	// idle and checking hide the entry.
	f.app.updateState = updateIdle
	f.app.notifyUpdate()
	f.tt.Frame()
	if f.tt.HasText("检查到更新 v0.2.1") {
		t.Errorf("idle shows sidebar entry: %v", f.tt.Texts())
	}
	f.app.updateState = updateChecking
	f.app.notifyUpdate()
	f.tt.Frame()
	if f.tt.HasText("检查到更新 v0.2.1") {
		t.Errorf("checking shows sidebar entry: %v", f.tt.Texts())
	}

	f.app.updateState = updateAvailable
	f.app.notifyUpdate()
	f.tt.Frame()
	if !f.tt.HasText("检查到更新 v0.2.1") || !f.tt.HasText("点击下载并更新") {
		t.Errorf("available sidebar entry missing: %v", f.tt.Texts())
	}

	f.app.updateState = updateDownloading
	f.app.updatePct.Set(420)
	f.app.notifyUpdate()
	f.tt.Frame()
	if !f.tt.HasText("检查到更新 v0.2.1") || !f.tt.HasText("42%") {
		t.Errorf("downloading sidebar progress missing: %v", f.tt.Texts())
	}
	f.app.updatePct.Set(730)
	f.tt.Frame()
	if !f.tt.HasText("73%") {
		t.Errorf("progress signal did not update percentage: %v", f.tt.Texts())
	}

	f.app.updateState = updateReady
	f.app.notifyUpdate()
	f.tt.Frame()
	if !f.tt.HasText("更新已就绪，点击重启更新") {
		t.Errorf("ready sidebar text missing: %v", f.tt.Texts())
	}

	f.app.updateState = updateRestarting
	f.app.notifyUpdate()
	f.tt.Frame()
	if !f.tt.HasText("正在重启更新") {
		t.Errorf("restarting sidebar text missing: %v", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestUpdateDownloadFailureAndRetry(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	relaunched := 0
	failed := true
	f.app.opts.CheckUpdate = func(ctx context.Context) (core.UpdateInfo, bool) {
		return core.UpdateInfo{Version: "0.2.1"}, true
	}
	f.app.opts.InstallUpdate = func(ctx context.Context, progress func(done, total int64)) error {
		if failed {
			return errors.New("disk full")
		}
		progress(1000, 1000)
		return nil
	}
	f.app.opts.Relaunch = func() { relaunched++ }

	f.app.StartSilentUpdateCheck()
	f.tt.Frame()
	f.click("检查到更新 v0.2.1")
	if f.app.updateState != updateAvailable {
		t.Fatalf("state after install failure = %s, want available", f.app.updateState)
	}
	if f.app.updateErr == "" || !strings.Contains(f.app.updateErr, "disk full") {
		t.Errorf("update error = %q", f.app.updateErr)
	}
	if !f.tt.HasText("检查到更新 v0.2.1") || !f.tt.HasText("上次下载失败，点击重试") {
		t.Errorf("retry entry missing after failure: %v", f.tt.Texts())
	}
	if relaunched != 0 {
		t.Errorf("relaunch after failed install = %d", relaunched)
	}

	failed = false
	f.click("检查到更新 v0.2.1")
	if f.app.updateErr != "" {
		t.Errorf("error not cleared on retry: %q", f.app.updateErr)
	}
	if relaunched != 1 || f.app.updateState != updateRestarting {
		t.Errorf("retry result = relaunch %d state %s", relaunched, f.app.updateState)
	}
}
