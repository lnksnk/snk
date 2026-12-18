package serversent

import (
	"context"
	"net/http"
)

type ServeSSEContextFunc func(ctx context.Context, w http.ResponseWriter, r *http.Request, ssn Session) error
