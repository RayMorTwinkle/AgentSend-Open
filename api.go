package main

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type object = map[string]any
type empty struct{}
type sendInput struct {
	Path    string `json:"path" jsonschema:"本机普通文件的路径"`
	To      string `json:"to" jsonschema:"收件人别名或本信箱的一次性投递凭单"`
	Message string `json:"message,omitempty"`
}
type downloadInput struct {
	Ref     string `json:"ref" jsonschema:"已批准的交付编号或一次性取件凭单"`
	OutPath string `json:"out_path" jsonschema:"本机目标路径或已有目录"`
}
type approvalInput struct {
	ID string `json:"id"`
}
type rejectionInput struct {
	ID     string `json:"id"`
	Reason string `json:"reason,omitempty"`
}
type receiptsInput struct {
	DeliveryID string `json:"delivery_id,omitempty"`
	Limit      int    `json:"limit,omitempty"`
}
type requestInput struct {
	Note string `json:"note,omitempty"`
	TTL  int    `json:"ttl,omitempty" jsonschema:"凭单有效秒数，默认 600"`
}
type linkInput struct {
	Path    string `json:"path"`
	Message string `json:"message,omitempty"`
	TTL     int    `json:"ttl,omitempty"`
}
type statusInput struct {
	DeliveryID string `json:"delivery_id"`
}

func add[In any](s *mcp.Server, name, description string, fn func(context.Context, In) (any, error)) {
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: description}, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		out, err := fn(ctx, in)
		return nil, out, err
	})
}

func (m *mailbox) server() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "agentsend-open", Version: "1.0.0"}, nil)
	add(s, "whoami", "查看本地别名与待处理件数", func(ctx context.Context, _ empty) (any, error) {
		var pending int
		err := m.db.QueryRowContext(ctx, "SELECT count(*) FROM deliveries WHERE recipient=? AND state='pending'", m.me).Scan(&pending)
		return object{"alias": m.me, "backend": "local", "pending": pending}, err
	})
	add(s, "send_file", "拷贝文件到共享本地信箱并提交审批", func(ctx context.Context, in sendInput) (any, error) {
		return m.submit(ctx, in.Path, in.To, in.Message, false, 0)
	})
	add(s, "check_inbox", "列出当前别名待处理、可下载的交付", func(ctx context.Context, _ empty) (any, error) {
		items, err := m.list(ctx, false)
		return object{"deliveries": items}, err
	})
	add(s, "list_pending", "列出需要当前别名审批的交付", func(ctx context.Context, _ empty) (any, error) {
		items, err := m.list(ctx, true)
		return object{"deliveries": items}, err
	})
	add(s, "approve_transfer", "批准一项待处理的交付", func(ctx context.Context, in approvalInput) (any, error) { return m.decide(ctx, in.ID, "approved", "") })
	add(s, "reject_transfer", "拒绝一项待处理的交付", func(ctx context.Context, in rejectionInput) (any, error) {
		return m.decide(ctx, in.ID, "rejected", in.Reason)
	})
	add(s, "download_file", "校验文件后写入指定位置，记录本地回执", func(ctx context.Context, in downloadInput) (any, error) {
		d, p, err := m.download(ctx, in.Ref, in.OutPath)
		return object{"delivery": d, "path": p}, err
	})
	add(s, "check_receipts", "查看与当前别名有关的本地交付记录，按新到旧排列", func(ctx context.Context, in receiptsInput) (any, error) {
		events, err := m.receipts(ctx, in.DeliveryID, in.Limit)
		return object{"receipts": events, "kind": "local_history"}, err
	})
	add(s, "create_upload_request", "生成一次性本地投递凭单，发送者可将其作为 send_file 的 to 参数", func(ctx context.Context, in requestInput) (any, error) {
		exp, err := expiresIn(in.TTL)
		if err != nil {
			return nil, err
		}
		ref := newID(uploadPrefix)
		_, err = m.db.ExecContext(ctx, "INSERT INTO requests(ref,owner,note,expires) VALUES(?,?,?,?)", ref, m.me, in.Note, exp)
		return object{"ref": ref, "note": in.Note, "expires_unix": exp}, err
	})
	add(s, "create_link", "生成本信箱内的一次性取件凭单，可交给 download_file", func(ctx context.Context, in linkInput) (any, error) {
		exp, err := expiresIn(in.TTL)
		if err != nil {
			return nil, err
		}
		d, err := m.submit(ctx, in.Path, "", in.Message, true, exp)
		return object{"ref": pickupPrefix + d.ID, "delivery": d}, err
	})
	add(s, "list_peers", "列出曾在此信箱中启动的本地别名", func(ctx context.Context, _ empty) (any, error) {
		items, err := m.peers(ctx)
		return object{"peers": items}, err
	})
	add(s, "get_status", "查询当前别名参与的交付", func(ctx context.Context, in statusInput) (any, error) {
		return readDelivery(m.db.QueryRowContext(ctx, "SELECT "+fields+" FROM deliveries WHERE id=? AND (sender=? OR recipient=?)", in.DeliveryID, m.me, m.me))
	})
	return s
}
