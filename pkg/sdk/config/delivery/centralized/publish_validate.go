package centralized

import "fmt"

func validatePublishYAML(yaml []byte) error {
	if len(yaml) == 0 {
		return fmt.Errorf("centralized publish: empty config")
	}
	return nil
}
