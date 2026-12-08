package webui

import "net/http"

func NewHandler() (http.Handler, error) {
	assets, err := Assets()
	if err != nil {
		return nil, err
	}

	return http.FileServer(http.FS(assets)), nil
}
