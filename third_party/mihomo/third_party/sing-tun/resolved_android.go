package tun

// Android supplies its VPN DNS settings through VpnService.
func SystemdResolvedActive() bool { return false }

func (t *NativeTun) setSearchDomainForSystemdResolved(bool) error { return nil }
