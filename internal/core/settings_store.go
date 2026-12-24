package core

import (
	"context"
	"reflect"
	"time"

	"go.uber.org/zap"
)

// settingsSaveTimeout bounds one save of the settings.
const settingsSaveTimeout = 5 * time.Second

// SettingsStore keeps the room's settings across restarts.
type SettingsStore interface {
	// LoadSettings returns what was last saved; nil when nothing was.
	LoadSettings(ctx context.Context) (*SavedSettings, error)
	// SaveSettings replaces what is saved.
	SaveSettings(ctx context.Context, saved *SavedSettings) error
}

// SavedSettings are the settings as an administrator left them, and what the
// flags said when they did: a setting whose flag has changed since takes the
// new flag value on restore, so an edited env file still means something.
type SavedSettings struct {
	Settings RoomSettings
	Flags    RoomSettings
}

// SetSettingsStore keeps the settings in store and takes back what it holds,
// merged with the flags (mergeSavedSettings). Called before Start, so a saved
// song quiz starts the way --song-quiz does. A failed load, or saved settings
// that no longer hold (a language the build dropped), leave the flags.
func (d *Dispatcher) SetSettingsStore(ctx context.Context, store SettingsStore) {
	saved, err := store.LoadSettings(ctx)
	if err != nil {
		d.logger.Warn("Could not load the room settings, starting from the flags", zap.Error(err))
	}

	d.settings.mu.Lock()
	d.seedSettingsLocked()
	d.settings.store = store

	if err != nil || saved == nil {
		d.settings.mu.Unlock()

		return
	}

	restored, overridden := mergeSavedSettings(d.settings.flags, saved)
	if validErr := restored.Validate(); validErr != nil {
		d.settings.mu.Unlock()
		d.logger.Warn("The saved room settings no longer hold, starting from the flags", zap.Error(validErr))

		return
	}

	restored.ScreenLanguages, _ = ScreenLanguagesFrom(restored.ScreenLanguages)
	d.settings.current = restored
	observer := d.settings.observer
	d.settings.mu.Unlock()

	if d.floodgate != nil {
		d.floodgate.SetLimit(restored.FloodLimitPerMinute)
	}

	d.logger.Info("Restored the room settings",
		zap.Strings("changedFlagsWin", overridden),
		zap.String("mood", string(restored.Mood)),
		zap.Bool("songQuiz", restored.SongQuiz))

	if observer != nil {
		observer(restored.clone())
	}
}

// mergeSavedSettings is the saved settings, except that a setting whose flag
// differs from what the flags said at the save takes the flag. It goes field
// by field over RoomSettings, so a setting added later is covered too; it
// returns the names of the fields a flag decided.
func mergeSavedSettings(flags RoomSettings, saved *SavedSettings) (merged RoomSettings, overridden []string) {
	merged = flags.clone()
	out := reflect.ValueOf(&merged).Elem()
	was := reflect.ValueOf(saved.Flags)
	chosen := reflect.ValueOf(saved.Settings.clone())
	now := reflect.ValueOf(flags)

	for i := range out.NumField() {
		if !reflect.DeepEqual(was.Field(i).Interface(), now.Field(i).Interface()) {
			overridden = append(overridden, out.Type().Field(i).Name)

			continue
		}

		out.Field(i).Set(chosen.Field(i))
	}

	return merged, overridden
}

// savedSettingsLocked is what a save writes now. Callers hold d.settings.mu.
func (d *Dispatcher) savedSettingsLocked() *SavedSettings {
	if d.settings.store == nil {
		return nil
	}

	return &SavedSettings{Settings: d.settings.current.clone(), Flags: d.settings.flags.clone()}
}

// saveSettings writes the settings to the store, if there is one. A failed
// save leaves them in memory until the next restart and is never refused.
func (d *Dispatcher) saveSettings(ctx context.Context, saved *SavedSettings) {
	if saved == nil {
		return
	}

	d.settings.mu.Lock()
	store := d.settings.store
	d.settings.mu.Unlock()

	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settingsSaveTimeout)
	defer cancel()

	if err := store.SaveSettings(saveCtx, saved); err != nil {
		d.logger.Warn("Could not save the room settings; they last until the next restart", zap.Error(err))
	}
}
