package repository

type ApplicationSettingsRepository interface {
	GetAppSetting(string) (string, error)
	SaveAppSetting(string, string) error
}
