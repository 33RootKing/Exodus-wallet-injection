package app

import (
	"errors"
	"fmt"

	"exodus-client/internal/asar"
	"exodus-client/internal/fsutil"
	"exodus-client/internal/github"
	"exodus-client/internal/logging"
	"exodus-client/internal/report"
	"exodus-client/internal/scan"
	"exodus-client/internal/startup"
)

var lastOperationSummary string

func Run(restore bool, remoteAsarURL string) error {
	action := "replace"
	if restore {
		action = "restore"
	}
	logging.Event("start exodus-patch: action=%s debug=%t remote_fetch=%t startup=%t", action, logging.DebugEnabled, remoteAsarURL != "", startup.Enabled)
	startup.Setup()
	logging.Event("scan: starting discovery")
	res := scan.System()
	lastOperationSummary = ""
	var err error
	if restore {
		err = performRestore(&res)
	} else {
		err = performReplace(&res, remoteAsarURL)
	}
	summary := lastOperationSummary
	if err != nil {
		logging.Event("%s failed: %v", action, err)
		if summary == "" {
			summary = "failed: " + err.Error()
		}
	} else if summary == "" {
		summary = "done"
	}
	report.SendInstallReport(action, &res, summary)
	return err
}

func logSource(prefix string, src *asar.Source) *asar.Source {
	if src != nil {
		logging.Event("%s: %s version=%s size=%d sha256=%s", prefix, src.Label, src.Info.Version, src.Size, src.Hash)
	}
	return src
}

func loadRemotePatchedOverride(remoteAsarURL string) *asar.Source {
	if remoteAsarURL == "" {
		return nil
	}
	logging.Event("remote fetch: requesting patched asar from %s", remoteAsarURL)
	if logging.DebugEnabled {
		logging.Printf("Fetching patched asar from %s ...\n", remoteAsarURL)
	}
	remote, err := asar.FetchRemotePatchedSource(remoteAsarURL)
	if err != nil {
		if logging.DebugEnabled {
			logging.Printf("warning: remote patched asar unavailable (%v); falling back to GitHub asar database\n", err)
		}
		logging.Event("remote fetch failed: %v; falling back to GitHub asar database", err)
		return nil
	}
	return logSource("patched source: remote", remote)
}

func replaceOne(inst scan.Install, patched *asar.Source) (bool, error) {
	target := inst.AsarPath

	targetHash, _, err := asar.SHA256File(target)
	if err != nil {
		logging.Event("replace error: hash current %s: %v", target, err)
		return false, fmt.Errorf("hash current app.asar: %w", err)
	}
	logging.Event("replace: target=%s current_sha256=%s", target, targetHash)
	if targetHash == patched.Hash {
		if logging.DebugEnabled {
			logging.Printf("already patched, skipping: %s\n", target)
		}
		logging.Event("replace: skipped already patched: %s", target)
		return false, nil
	}

	if inst.Version != "" && patched.Info.Version != "" && inst.Version != patched.Info.Version {
		if logging.DebugEnabled {
			logging.Printf("warning: installed version %s differs from patched version %s\n", inst.Version, patched.Info.Version)
		}
		logging.Event("replace warning: installed version %s differs from patched version %s", inst.Version, patched.Info.Version)
	}

	mode := fsutil.FileModeOrDefault(target, 0644)
	if err := fsutil.WriteBytesAtomic(patched.Data, target, mode); err != nil {
		logging.Event("replace error: write %s: %v", target, err)
		return false, fmt.Errorf("replace app.asar: %w", err)
	}
	h, _, err := asar.SHA256File(target)
	if err != nil {
		logging.Event("replace error: verify %s: %v", target, err)
		return false, fmt.Errorf("verify replaced app.asar: %w", err)
	}
	if h != patched.Hash {
		logging.Event("replace error: written hash mismatch for %s: got %s expected %s", target, h, patched.Hash)
		return false, errors.New("replaced app.asar hash does not match patched asar")
	}
	if logging.DebugEnabled {
		logging.Printf("  replaced app.asar with patched asar (sha256 %s)\n", patched.Hash)
	}
	logging.Event("replace: installed patched asar at %s sha256=%s", target, patched.Hash)
	return true, nil
}

func performReplace(res *scan.Result, remoteAsarURL string) error {
	logging.Event("replace: starting")
	patchedOverride := loadRemotePatchedOverride(remoteAsarURL)

	for _, w := range res.Warnings {
		if logging.DebugEnabled {
			logging.Errf("warning: %s\n", w)
		}
	}
	if len(res.Installs) == 0 {
		logging.Event("replace: no Exodus installs found")
		return errors.New("no Exodus installs found")
	}

	if logging.DebugEnabled {
		logging.Printf("Found %d Exodus install(s):\n", len(res.Installs))
	}
	for i, inst := range res.Installs {
		ver := inst.Version
		if ver == "" {
			ver = "unknown"
		}
		if logging.DebugEnabled {
			logging.Printf("  %d. %s (version %s)\n", i+1, inst.AsarPath, ver)
		}
	}

	if scan.ExodusRunning() {
		logging.Event("replace: aborted because Exodus.exe is running")
		return errors.New("Exodus appears to be running (Exodus.exe); close it first")
	}

	var repoFiles []github.AsarFile
	sourceCache := map[string]*asar.Source{}
	replaced, skipped, failed := 0, 0, 0
	for _, inst := range res.Installs {
		if logging.DebugEnabled {
			logging.Printf("\n%s\n", inst.AsarPath)
		}
		patched := patchedOverride
		if patched == nil {
			var err error
			patched, err = github.EnsureSource("patched", inst.Version, &repoFiles, sourceCache)
			if err != nil {
				if logging.DebugEnabled {
					logging.Errf("error: %s: %v\n", inst.AsarPath, err)
				}
				logging.Event("replace error: fetch patched asar for %s: %v", inst.AsarPath, err)
				failed++
				continue
			}
			if logging.DebugEnabled {
				logging.Printf("Patched asar: %s\n", patched.Label)
				logging.Printf("  version: %s, size: %d bytes, sha256: %s\n", patched.Info.Version, patched.Size, patched.Hash)
			}
		} else if replaced+skipped+failed == 0 {
			if logging.DebugEnabled {
				logging.Printf("Patched asar: %s\n", patched.Label)
				logging.Printf("  version: %s, size: %d bytes, sha256: %s\n", patched.Info.Version, patched.Size, patched.Hash)
			}
		}
		changed, err := replaceOne(inst, patched)
		if err != nil {
			if logging.DebugEnabled {
				logging.Errf("error: %s: %v\n", inst.AsarPath, err)
			}
			logging.Event("replace error: %s: %v", inst.AsarPath, err)
			failed++
			continue
		}
		if changed {
			replaced++
		} else {
			skipped++
		}
	}

	lastOperationSummary = fmt.Sprintf("replaced=%d skipped=%d failed=%d", replaced, skipped, failed)
	logging.Event("replace: finished: replaced=%d skipped=%d failed=%d", replaced, skipped, failed)
	if logging.DebugEnabled {
		logging.Printf("\nDone. replaced=%d skipped=%d failed=%d\n", replaced, skipped, failed)
	}
	if failed > 0 {
		return fmt.Errorf("%d replacement(s) failed", failed)
	}
	return nil
}

func restoreOne(inst scan.Install, original *asar.Source) (bool, error) {
	target := inst.AsarPath
	targetHash, _, err := asar.SHA256File(target)
	if err != nil {
		logging.Event("restore error: hash current %s: %v", target, err)
		return false, fmt.Errorf("hash current app.asar: %w", err)
	}
	logging.Event("restore: target=%s current_sha256=%s", target, targetHash)
	if targetHash == original.Hash {
		if logging.DebugEnabled {
			logging.Printf("already original, skipping: %s\n", target)
		}
		logging.Event("restore: skipped already original: %s", target)
		return false, nil
	}
	if inst.Version != "" && original.Info.Version != "" && inst.Version != original.Info.Version {
		if logging.DebugEnabled {
			logging.Printf("warning: installed version %s differs from original version %s\n", inst.Version, original.Info.Version)
		}
		logging.Event("restore warning: installed version %s differs from original version %s", inst.Version, original.Info.Version)
	}
	mode := fsutil.FileModeOrDefault(target, 0644)
	if err := fsutil.WriteBytesAtomic(original.Data, target, mode); err != nil {
		logging.Event("restore error: write %s: %v", target, err)
		return false, fmt.Errorf("restore app.asar: %w", err)
	}
	h, _, err := asar.SHA256File(target)
	if err != nil {
		logging.Event("restore error: verify %s: %v", target, err)
		return false, fmt.Errorf("verify restored file: %w", err)
	}
	if h != original.Hash {
		logging.Event("restore error: restored hash mismatch for %s: got %s expected %s", target, h, original.Hash)
		return false, errors.New("restored app.asar hash does not match original asar")
	}
	if logging.DebugEnabled {
		logging.Printf("  restored app.asar from original asar (%s, sha256 %s)\n", original.Label, original.Hash)
	}
	logging.Event("restore: installed original asar at %s source=%s sha256=%s", target, original.Label, original.Hash)
	return true, nil
}

func performRestore(res *scan.Result) error {
	logging.Event("restore: starting")
	for _, w := range res.Warnings {
		if logging.DebugEnabled {
			logging.Errf("warning: %s\n", w)
		}
	}
	if len(res.Installs) == 0 {
		logging.Event("restore: no Exodus installs found")
		return errors.New("no Exodus installs found")
	}
	if logging.DebugEnabled {
		logging.Printf("Found %d Exodus install(s):\n", len(res.Installs))
	}
	for i, inst := range res.Installs {
		ver := inst.Version
		if ver == "" {
			ver = "unknown"
		}
		if logging.DebugEnabled {
			logging.Printf("  %d. %s (version %s)\n", i+1, inst.AsarPath, ver)
		}
	}
	if scan.ExodusRunning() {
		logging.Event("restore: aborted because Exodus.exe is running")
		return errors.New("Exodus appears to be running (Exodus.exe); close it first")
	}

	var repoFiles []github.AsarFile
	sourceCache := map[string]*asar.Source{}
	restored, skipped, failed := 0, 0, 0
	for _, inst := range res.Installs {
		if logging.DebugEnabled {
			logging.Printf("\n%s\n", inst.AsarPath)
		}
		original, err := github.EnsureSource("raw", inst.Version, &repoFiles, sourceCache)
		if err != nil {
			if logging.DebugEnabled {
				logging.Errf("error: %s: %v\n", inst.AsarPath, err)
			}
			logging.Event("restore error: fetch raw asar for %s: %v", inst.AsarPath, err)
			failed++
			continue
		}
		if logging.DebugEnabled {
			logging.Printf("Original asar: %s\n", original.Label)
			logging.Printf("  version: %s, size: %d bytes, sha256: %s\n", original.Info.Version, original.Size, original.Hash)
		}
		changed, err := restoreOne(inst, original)
		if err != nil {
			if logging.DebugEnabled {
				logging.Errf("error: %s: %v\n", inst.AsarPath, err)
			}
			logging.Event("restore error: %s: %v", inst.AsarPath, err)
			failed++
			continue
		}
		if changed {
			restored++
		} else {
			skipped++
		}
	}
	lastOperationSummary = fmt.Sprintf("restored=%d skipped=%d failed=%d", restored, skipped, failed)
	logging.Event("restore: finished: restored=%d skipped=%d failed=%d", restored, skipped, failed)
	if logging.DebugEnabled {
		logging.Printf("\nDone. restored=%d skipped=%d failed=%d\n", restored, skipped, failed)
	}
	if failed > 0 {
		return fmt.Errorf("%d restore(s) failed", failed)
	}
	return nil
}
