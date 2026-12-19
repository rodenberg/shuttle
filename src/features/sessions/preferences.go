package sessions

import (
	"time"

	"shuttle/src/shared/preferences"
)

// Setting keys owned by the sessions feature.
const (
	keyRestore           = "sessions.restore"
	keyTimeoutSeconds    = "network.timeoutSeconds"
	keyKeepAliveSeconds  = "network.keepAliveSeconds"
	keyReconnectAttempts = "network.reconnectAttempts"
	keyProxy             = "network.proxy"
	keyWriteLogsToFile   = "logs.writeToFile"
	keyDoubleClick       = "files.doubleClickAction"
	keySizeUnits         = "files.sizeUnits"
	keyShowHidden        = "files.showHidden"
	keyFoldersFirst      = "files.foldersFirst"
)

const (
	defaultTimeoutSeconds    = 30
	defaultKeepAliveSeconds  = 30
	defaultReconnectAttempts = 3
	maximumTimeoutSeconds    = 600
	maximumKeepAliveSeconds  = 3600
	maximumReconnectAttempts = 10
)

// Proxy is the proxy setting.
type Proxy struct {
	Kind string `json:"kind"` // none | system | socks5 | http
	Host string `json:"host"`
	Port int    `json:"port"`
	User string `json:"user"`
}

// Preferences are the settings of sessions and the network.
type Preferences struct {
	RestoreTabs       bool  `json:"restoreTabs"`
	TimeoutSeconds    int   `json:"timeoutSeconds"`
	KeepAliveSeconds  int   `json:"keepAliveSeconds"`
	ReconnectAttempts int   `json:"reconnectAttempts"`
	Proxy             Proxy `json:"proxy"`
	WriteLogsToFile   bool  `json:"writeLogsToFile"`
	// DoubleClickAction is transfer, edit or nothing.
	DoubleClickAction string `json:"doubleClickAction"`
	// SizeUnits is decimal (1 MB = 1,000,000 B, as Finder) or binary.
	SizeUnits    string `json:"sizeUnits"`
	ShowHidden   bool   `json:"showHidden"`
	FoldersFirst bool   `json:"foldersFirst"`
}

func readPreferences(store preferences.Store) Preferences {
	proxy := Proxy{Kind: "none"}
	preferences.JSON(store, keyProxy, &proxy)
	return Preferences{
		RestoreTabs:       preferences.Bool(store, keyRestore, true),
		TimeoutSeconds:    preferences.Int(store, keyTimeoutSeconds, defaultTimeoutSeconds, 1, maximumTimeoutSeconds),
		KeepAliveSeconds:  preferences.Int(store, keyKeepAliveSeconds, defaultKeepAliveSeconds, 0, maximumKeepAliveSeconds),
		ReconnectAttempts: preferences.Int(store, keyReconnectAttempts, defaultReconnectAttempts, 0, maximumReconnectAttempts),
		Proxy:             proxy,
		WriteLogsToFile:   preferences.Bool(store, keyWriteLogsToFile, false),
		DoubleClickAction: preferences.Text(store, keyDoubleClick, "transfer", "transfer", "edit", "nothing"),
		SizeUnits:         preferences.Text(store, keySizeUnits, "decimal", "decimal", "binary"),
		ShowHidden:        preferences.Bool(store, keyShowHidden, false),
		FoldersFirst:      preferences.Bool(store, keyFoldersFirst, true),
	}
}

func writePreferences(store preferences.Store, values Preferences) error {
	for _, write := range []func() error{
		func() error { return preferences.SetBool(store, keyRestore, values.RestoreTabs) },
		func() error {
			return preferences.SetInt(store, keyTimeoutSeconds, max(1, min(values.TimeoutSeconds, maximumTimeoutSeconds)))
		},
		func() error {
			return preferences.SetInt(store, keyKeepAliveSeconds, max(0, min(values.KeepAliveSeconds, maximumKeepAliveSeconds)))
		},
		func() error {
			return preferences.SetInt(store, keyReconnectAttempts, max(0, min(values.ReconnectAttempts, maximumReconnectAttempts)))
		},
		func() error { return preferences.SetJSON(store, keyProxy, values.Proxy) },
		func() error { return preferences.SetBool(store, keyWriteLogsToFile, values.WriteLogsToFile) },
		func() error {
			return store.Set(keyDoubleClick, oneOf(values.DoubleClickAction, "transfer", "transfer", "edit", "nothing"))
		},
		func() error { return store.Set(keySizeUnits, oneOf(values.SizeUnits, "decimal", "decimal", "binary")) },
		func() error { return preferences.SetBool(store, keyShowHidden, values.ShowHidden) },
		func() error { return preferences.SetBool(store, keyFoldersFirst, values.FoldersFirst) },
	} {
		if err := write(); err != nil {
			return err
		}
	}
	return nil
}

func (values Preferences) timeout() time.Duration {
	return time.Duration(values.TimeoutSeconds) * time.Second
}

func (values Preferences) keepAlive() time.Duration {
	return time.Duration(values.KeepAliveSeconds) * time.Second
}

// oneOf returns value when allowed, else the fallback.
func oneOf(value string, fallback string, allowed ...string) string {
	for _, candidate := range allowed {
		if candidate == value {
			return value
		}
	}
	return fallback
}
