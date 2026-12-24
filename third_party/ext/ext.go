// Package ext stands in for Traefik's own empty extension module, which its
// repository replaces with a local folder and so never publishes.
package ext

// HTTP is a dynamic.HTTP extension.
type HTTP struct{}

// Router is a dynamic.Router extension.
type Router struct{}
