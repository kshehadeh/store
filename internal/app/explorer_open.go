package app

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"

	"github.com/kshehadeh/store/internal/provider"
)

func (a *App) openProviderItem(ctx context.Context, id string) error {
	linker, ok := a.Provider.(provider.ItemLinker)
	if !ok {
		return errors.New("this provider does not support opening items")
	}
	link, err := linker.ItemLink(ctx, id)
	if err != nil {
		return err
	}

	var opener string
	switch runtime.GOOS {
	case "darwin":
		opener = "open"
	case "linux":
		opener = "xdg-open"
	default:
		return errors.New("opening provider items is not supported on this platform")
	}
	if err := exec.CommandContext(ctx, opener, link).Run(); err != nil {
		return fmt.Errorf("could not open the item link with %s: %w", opener, err)
	}
	return nil
}
