package connect

import (
	"maps"
	"os"

	"github.com/sepcy/zingatia/internal/config"
)

// Save writes the values that are new. The environment also gets them, because config reads the settings there.
func Save(values, current map[string]string) error {
	changes := maps.Clone(values)
	maps.DeleteFunc(changes, func(key, value string) bool { return value == current[key] })
	if len(changes) > 0 {
		if err := config.SaveSettings(changes); err != nil {
			return err
		}
	}
	maps.Copy(current, changes)
	_, err := SetEnv(values)
	return err
}

// SetEnv gives the values that the environment had before.
func SetEnv(values map[string]string) (map[string]string, error) {
	old := map[string]string{}
	for key, value := range values {
		old[key] = os.Getenv(key)
		if err := config.Setenv(key, value); err != nil {
			return nil, err
		}
	}
	return old, nil
}
