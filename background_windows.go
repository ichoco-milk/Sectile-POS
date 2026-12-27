package main

import "golang.org/x/sys/windows/registry"

// prefersDark tells whether the user has the dark theme in Windows. Wails cannot say it before it runs.
func prefersDark() bool {
	const path = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	usesLight, _, err := key.GetIntegerValue("AppsUseLightTheme")
	return err == nil && usesLight == 0
}
