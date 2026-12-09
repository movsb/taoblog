package begin

import (
	"context"
	"io"
	"testing"

	"github.com/movsb/taoblog/protocols/clients"
	"github.com/movsb/taoblog/protocols/go/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type listFilesClient struct {
	proto.TaoBlogClient
	err error
}

func (c listFilesClient) ListPostFiles(context.Context, *proto.ListPostFilesRequest, ...grpc.CallOption) (*proto.ListPostFilesResponse, error) {
	return nil, c.err
}

func TestBackupFilesListError(t *testing.T) {
	for _, code := range []codes.Code{codes.Unimplemented, codes.PermissionDenied, codes.Unavailable, codes.Unknown} {
		t.Run(code.String(), func(t *testing.T) {
			client := NewBackupClient(&clients.ProtoClient{Blog: listFilesClient{err: status.Error(code, "list failed")}})
			err := client.BackupFiles(123, func(*proto.FileSpec, io.Reader) error {
				t.Fatal("must not write files when listing fails")
				return nil
			})
			want := code
			if code == codes.Unimplemented {
				want = codes.OK
			}
			if status.Code(err) != want {
				t.Fatalf("got %v, want %v", err, want)
			}
		})
	}
}
