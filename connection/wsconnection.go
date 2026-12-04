package connection

import (
	"maps"
	"net/http"
	"net/http/cookiejar"
	"time"

	"github.com/pkg/errors"
	"github.com/qlik-oss/gopherciser/enigmahandlers"
	"github.com/qlik-oss/gopherciser/session"
)

type (
	// ConnectWsSettings app and server settings using WS
	ConnectWsSettings struct{}
)

// GetConnectFunc get ws connect function
func (connectWs *ConnectWsSettings) GetConnectFunc(sessionState *session.State, connectionSettings *ConnectionSettings, appGUID, externalhost string, headers, customHeaders http.Header, timeout time.Duration) ConnectFunc {
	resolveIdentity := connectionSettings.identityResolver(sessionState)
	return func(reconnect bool) (string, error) {
		if sessionState == nil {
			return appGUID, errors.New("Session state is nil")
		}

		if sessionState.Connection == nil {
			sessionState.Connection = new(enigmahandlers.SenseConnection)
		} else {
			sessionState.Disconnect()
		}

		sense := enigmahandlers.NewSenseUplink(sessionState.BaseContext(), sessionState.LogEntry, sessionState.RequestMetrics, sessionState.TrafficLogger(), connectionSettings.MaxFrameSize)
		sessionState.Connection.SetSense(sense)

		identity, err := resolveIdentity()
		if err != nil {
			return appGUID, errors.WithStack(err)
		}

		url, err := connectionSettings.EngineUrlWithIdentity(appGUID, externalhost, identity)
		if err != nil {
			return appGUID, errors.WithStack(err)
		}

		if sessionState.Cookies == nil {
			sessionState.Cookies, err = cookiejar.New(nil)
			if err != nil {
				return appGUID, errors.Wrap(err, "failed creating cookie jar")
			}
		}

		// Connect
		ctx, cancel := sessionState.ContextWithTimeout(sessionState.BaseContext())
		defer cancel()

		// combine headers for connection
		connectHeaders := make(http.Header)
		maps.Copy(connectHeaders, headers)
		maps.Copy(connectHeaders, customHeaders)
		if err := sense.Connect(ctx, url.String(), connectHeaders, sessionState.Cookies, connectionSettings.Allowuntrusted, timeout, reconnect); err != nil {
			return appGUID, errors.Wrap(err, "Failed connecting to sense server")
		}

		sense.OnUnexpectedDisconnect(sessionState.WSFailed)

		return appGUID, nil
	}
}

// Validate open app scenario item
func (connectWs *ConnectWsSettings) Validate() error {
	return nil
}
