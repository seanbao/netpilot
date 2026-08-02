//go:build !android || !cmfa

package mihomo

import "errors"

func applySystemDNS([]string) error {
	return errors.New("Mihomo system DNS updates require an Android CMFA build")
}
