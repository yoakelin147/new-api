package dto

const (
	SeedanceAssetsRoute      = "/v1/seedance/assets"
	SeedanceAssetsYujingPath = "/seedance-gateway"
	SeedanceAssetsK23Path    = "/seedance/assets/"
	SeedanceAssetsVersion    = "2024-01-01"
)

// SeedanceAssetSupplierPath is deliberately opt-in and limited to the two documented protocols.
func (s ChannelSettings) SeedanceAssetSupplierPath() string {
	for _, rule := range s.RequestPathRewrite {
		if len(rule.Conditions) == 1 && rule.Conditions["request_path"] == SeedanceAssetsRoute {
			switch rule.TargetPath {
			case SeedanceAssetsYujingPath, SeedanceAssetsK23Path:
				return rule.TargetPath
			}
			return ""
		}
	}
	return ""
}
