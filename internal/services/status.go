package services

import (
	"maps"

	"github.com/Laky-64/gologging"
	"github.com/TGScheme/TLExtractorBot/internal/assets"
	"github.com/TGScheme/TLExtractorBot/internal/telegram/bot"
)

const (
	stageDownloading = 0
	stageDecompiling = 1
	stageExtracting  = 2
	stagePublishing  = 3
)

func statusArgs(update UpdateInfo, isPatch bool, stage int, progress int64) map[string]any {
	return map[string]any{
		"update": update, "is_patch": isPatch && stage == stagePublishing, "stage": stage, "progress": progress,
	}
}

func (s *Service) updateStatus(update UpdateInfo, isPatch bool, stage int, progress int64) {
	args := statusArgs(update, isPatch, stage, progress)
	s.rememberStatus(args)
	s.bot.UpdateRichStatus(assets.Render("status_message", args), nil)
}

func (s *Service) rememberStatus(args map[string]any) {
	s.statusLock.Lock()
	s.lastStatus = args
	s.statusLock.Unlock()
}

func (s *Service) reportFailedStatus(failure postFailure, skipped bool) {
	s.statusLock.Lock()
	args := maps.Clone(s.lastStatus)
	s.statusLock.Unlock()
	if args == nil {
		return
	}
	delete(args, "ai_busy")
	args["failed"] = true
	args["skipped"] = skipped
	args["attempt"] = failure.attempts
	args["max_attempts"] = maxPostAttempts
	args["retry_at"] = failure.retryAt.UTC().Format("15:04")
	if err := s.bot.SettleStatus(assets.Render("status_message", args)); err != nil {
		gologging.Error("telegram: unable to report the failure in the status message:", err)
	}
}

func (s *Service) updateAIStatus(update UpdateInfo, isPatch bool, draftURL string) {
	args := statusArgs(update, isPatch, stagePublishing, 100)
	args["ai_busy"] = true
	args["ai_provider"] = s.llm.ActiveKind()
	args["has_draft"] = draftURL != ""
	s.rememberStatus(args)
	var button *bot.StatusButton
	if draftURL != "" {
		button = &bot.StatusButton{Text: "Technical Changes", URL: draftURL}
	}
	s.bot.UpdateRichStatus(assets.Render("status_message", args), button)
}

func initialStage(source string) int {
	if source == "android" {
		return stageDownloading
	}
	return stageExtracting
}
