import React, { useState } from 'react';
import { CodeBlock, Dialog, Tabs } from '@tokeny/ui';

interface Props {
  open: boolean;
  onClose: () => void;
  templateId: string;
  templateName: string;
}

export const EmbedModal: React.FC<Props> = ({ open, onClose, templateId, templateName }) => {
  const [tab, setTab] = useState<'html' | 'curl' | 'python' | 'java'>('html');

  const origin = typeof window !== 'undefined' ? window.location.origin : '';
  const tplId = templateId || 'tpl_xxx';
  const tplLabel = templateName || '当前模板';

  const snippets: Record<typeof tab, { lang: string; code: string }> = {
    html: {
      lang: 'html',
      code: `<!-- Web Component 前端嵌入：兼容 Vue / React / 原生 HTML -->
<script src="${origin}/sdk/inkgrid-sdk.umd.js"></script>

<inkgrid-viewer
  id="viewer"
  server="${origin}"
  template-id="${tplId}"
  api-key="<YOUR_API_KEY>"
  style="width: 100%; height: 760px;">
</inkgrid-viewer>

<script>
  document.getElementById('viewer').setData({
    order: { orderNo: 'SH-2026-888', customer: '示例科技有限公司', date: '2026-12-06' }
  });
</script>`,
    },
    curl: {
      lang: 'bash',
      code: `# 标准 REST 接口渲染导出 PDF（请在「开放 API 密钥」签发 X-API-Key）
curl -X POST "${origin}/api/v1/templates/${tplId}/render" \\
  -H "X-API-Key: <YOUR_API_KEY>" \\
  -H "Content-Type: application/json" \\
  -d '{
    "format": "pdf",
    "datasets": {
      "order": { "orderNo": "SH-2026-888", "customer": "星辰精密" }
    }
  }' --output report.pdf`,
    },
    python: {
      lang: 'python',
      code: `# Python / FastAPI / Django 调用导出 PDF 或 Excel (.xlsx)
import requests

resp = requests.post(
    "${origin}/api/v1/templates/${tplId}/render",
    headers={"X-API-Key": "<YOUR_API_KEY>"},
    json={
        "format": "pdf",
        "datasets": {"order": {"orderNo": "SH-2026-888", "customer": "星辰精密"}},
    },
    timeout=30,
)
resp.raise_for_status()
with open("report.pdf", "wb") as f:
    f.write(resp.content)`,
    },
    java: {
      lang: 'java',
      code: `// Java 11+ / Spring Boot 调用导出 PDF
HttpClient client = HttpClient.newHttpClient();
String body = """
  {"format":"pdf","datasets":{"order":{"orderNo":"SH-2026-888"}}}
""";
HttpRequest req = HttpRequest.newBuilder(URI.create("${origin}/api/v1/templates/${tplId}/render"))
    .header("X-API-Key", "<YOUR_API_KEY>")
    .header("Content-Type", "application/json")
    .POST(HttpRequest.BodyPublishers.ofString(body))
    .build();
byte[] pdfBytes = client.send(req, HttpResponse.BodyHandlers.ofByteArray()).body();`,
    },
  };

  return (
    <Dialog
      open={open}
      onOpenChange={(v) => { if (!v) onClose(); }}
      size="lg"
      title="前端嵌入与接口示例"
      description={`当前模板：${tplLabel}（通过「开放 API 密钥」签发 X-API-Key 鉴权）`}
    >
      <div className="space-y-4">
        <Tabs
          value={tab}
          onValueChange={(v) => setTab(v as typeof tab)}
          items={[
            { value: 'html', label: '<inkgrid-viewer> 前端嵌入' },
            { value: 'curl', label: 'REST API (cURL)' },
            { value: 'python', label: 'Python' },
            { value: 'java', label: 'Java' },
          ]}
        />
        <CodeBlock
          language={snippets[tab].lang}
          code={snippets[tab].code}
        />
      </div>
    </Dialog>
  );
};
