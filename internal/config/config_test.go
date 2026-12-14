package config

import (
	"testing"

	"github.com/hsrv/redmine-tech-radar/internal/model"
)

func TestValidateTextFormattingAndColors(t *testing.T) {
	cfg := DefaultConfig()
	cfg.DemoMode = true

	// Valid textile + hex colors
	cfg.Redmine.TextFormatting = "textile"
	cfg.Server.RadarColors = &model.RadarColors{
		RingBackgrounds:  []string{"#dbeafe", "#eff6ff"},
		InvestigatedFill: "#10b981",
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected valid config, got: %v", err)
	}

	// Invalid text_formatting
	cfg.Redmine.TextFormatting = "html"
	if err := cfg.Validate(); err == nil {
		t.Fatalf("expected error for invalid text_formatting")
	}

	// Invalid hex color (CSS injection guard)
	cfg.Redmine.TextFormatting = "auto"
	cfg.Server.RadarColors = &model.RadarColors{
		InvestigatedFill: "red;background:url(evil)",
	}
	if err := cfg.Validate(); err == nil {
		t.Fatalf("expected error for invalid hex color")
	}
}
