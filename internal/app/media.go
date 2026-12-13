package app

import "myade/internal/data"

func (a *App) readCachedMedia(att data.Attachment) ([]byte, error) {
	return a.media.Read(att)
}

func (a *App) cachedMediaFile(att data.Attachment) (string, error) {
	if _, err := a.readCachedMedia(att); err != nil {
		return "", err
	}
	return att.Path, nil
}
