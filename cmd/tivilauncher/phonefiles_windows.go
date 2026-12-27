package main

import (
	"context"
	"os"

	"tivilauncher/internal/module"
)

// exchanger is the module that has files for the phones.
func (l *Launcher) exchanger() (module.Exchanger, error) {
	if l.updating() {
		return nil, errBusy
	}
	for _, m := range l.modules {
		if files, ok := m.service.(module.Exchanger); ok {
			return files, nil
		}
	}
	return nil, errNotForPhones
}

func (l *Launcher) phoneGive(ctx context.Context, ticket string) (*os.File, error) {
	files, err := l.exchanger()
	if err != nil {
		return nil, err
	}
	return files.Give(ctx, ticket)
}

func (l *Launcher) phoneTake(ctx context.Context, sent module.Sent) (any, error) {
	files, err := l.exchanger()
	if err != nil {
		return nil, err
	}
	return files.Take(ctx, sent)
}
