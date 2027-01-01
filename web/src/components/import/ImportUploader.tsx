import { FileUp, Upload } from "lucide-react";
import { useRef, useState } from "react";
import { Panel, PanelHead, Spinner } from "@/components/common/Misc";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";

/** 贴的那一段有多少行。末尾的空行不算，跟服务端那个算法一样。 */
export function countListLines(text: string): number {
  const trimmed = text.replace(/[\r\n]+$/, "");
  if (trimmed === "") return 0;
  return trimmed.split("\n").length;
}

/**
 * 两种交法，交的是同一份清单：上传一个文件，或者直接贴一段。
 *
 * 跑着的时候两个「开始」都锁着：不然人以为没动静，又按一下，就导了两遍。
 */
export function ImportUploader({
  textLines,
  busy,
  onFile,
  onText,
}: {
  textLines: number;
  busy: boolean;
  onFile: (file: File) => void;
  onText: (text: string) => void;
}) {
  const [file, setFile] = useState<File | null>(null);
  const [text, setText] = useState("");
  const fileRef = useRef<HTMLInputElement>(null);
  const lines = countListLines(text);
  const tooMany = lines > textLines;

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
      <Panel>
        <PanelHead icon={Upload} title="上传文件" />
        <form
          className="flex flex-col gap-2.5 px-5 pb-5"
          onSubmit={(e) => {
            e.preventDefault();
            if (!file || busy) return;
            onFile(file);
          }}
        >
          <div className="flex items-center gap-2">
            <Label htmlFor="import-file" className="sr-only">
              上传文件
            </Label>
            <Input
              ref={fileRef}
              id="import-file"
              type="file"
              accept=".txt,.json"
              className="h-9 flex-1 file:mr-2.5 file:rounded-md file:border-0 file:bg-secondary file:px-2.5 file:py-1 file:text-[12px] file:text-secondary-foreground"
              onChange={(e) => setFile(e.target.files?.[0] ?? null)}
              disabled={busy}
            />
            <Button type="submit" size="sm" disabled={busy || !file}>
              {busy ? <Spinner className="h-3.5 w-3.5" /> : <FileUp className="h-3.5 w-3.5" />}
              开始
            </Button>
          </div>
          <p className="text-[12px] leading-4 text-muted-foreground">
            不想让明文密码走网络的话，在服务器上跑{" "}
            <code className="rounded bg-muted px-1 py-0.5 font-mono text-[11px]">mmxcode import --file accounts.txt</code>{" "}
            也一样。
          </p>
        </form>
      </Panel>

      <Panel>
        <PanelHead
          icon={Upload}
          title="或者直接贴清单"
          right={
            <span className={tooMany ? "num text-bad" : "num"} id="import-text-count">
              {lines} 行
            </span>
          }
        />
        <form
          className="flex flex-col gap-2.5 px-5 pb-5"
          onSubmit={(e) => {
            e.preventDefault();
            if (busy || tooMany || lines === 0) return;
            onText(text);
          }}
        >
          <Label htmlFor="import-text" className="sr-only">
            直接贴清单
          </Label>
          <Textarea
            id="import-text"
            rows={6}
            value={text}
            onChange={(e) => setText(e.target.value)}
            disabled={busy}
            placeholder={"a@example.com|pw\nb@example.com|pw"}
            className="font-mono text-[12px]"
          />
          <div className="flex items-center justify-between gap-2">
            <p className={tooMany ? "text-[12px] text-bad" : "text-[12px] text-muted-foreground"}>
              最多 {textLines} 行。{tooMany ? `这段有 ${lines} 行，太多了。` : ""}
            </p>
            <Button type="submit" size="sm" disabled={busy || tooMany || lines === 0}>
              {busy ? <Spinner className="h-3.5 w-3.5" /> : null}
              开始
            </Button>
          </div>
        </form>
      </Panel>
    </div>
  );
}