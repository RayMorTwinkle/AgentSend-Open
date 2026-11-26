"use strict";

const el = (id) => document.getElementById(id);
const scenes = {
  ready:    [0, "发送方 · Alice", "文件已准备好", "投件后切换到接收方视角，查看同一份交付请求。", "投递文件 →"],
  pending:  [1, "接收方 · Bob", "收到一份待审批文件", "同意后可以取件；拒收会结束本次交接。", "同意接收 →"],
  approved: [2, "接收方 · Bob", "可以取件了", "读取已投递的字节副本，分别计算发件和收件的 SHA-256。", "取件并核对 →"],
  done:     [3, "内容核对 · SHA-256", "两端文件内容一致", "两次计算得到相同的摘要。现在可以把这份样本保存到本机。", ""],
  rejected: [1, "接收方 · Bob", "收件人已拒收", "本次交接到此结束。重新开始可以尝试同意接收。", ""],
  failed:   [3, "内容核对", "本页未能完成核对", "请通过 localhost 或 HTTPS 打开本页以使用浏览器摘要功能。也可运行下方的 Go 示例。", ""]
};
const source = new TextEncoder().encode("下一站见。\nAgentSend\n");
let scene = "ready";
let parcel;
let downloadUrl;

function show(next) {
  scene = next;
  const [current, actor, title, description, action] = scenes[next];
  el("actor").textContent = actor;
  el("stage").textContent = title;
  el("explain").textContent = description;
  el("advance").textContent = action;
  el("advance").hidden = !action;
  el("decline").hidden = next !== "pending";
  el("reset").hidden = !["done", "rejected", "failed"].includes(next);
  el("save").hidden = next !== "done";
  el("digest-box").hidden = next !== "done";
  Array.from(el("rail").children).forEach((step, i) => {
    step.classList.toggle("past", i < current);
    if (i === current) step.setAttribute("aria-current", "step");
    else step.removeAttribute("aria-current");
  });
  if (!action) el(next === "done" ? "save" : "reset").focus({ preventScroll: true });
}

async function digest(bytes) {
  const hash = await crypto.subtle.digest("SHA-256", bytes);
  return Array.from(new Uint8Array(hash), n => n.toString(16).padStart(2, "0")).join("");
}

el("advance").addEventListener("click", async () => {
  if (scene === "ready") {
    parcel = new Blob([source], { type: "text/plain;charset=utf-8" });
    show("pending");
  } else if (scene === "pending") {
    show("approved");
  } else if (scene === "approved") {
    el("advance").disabled = true;
    try {
      const received = await parcel.arrayBuffer();
      const [a, b] = await Promise.all([digest(source), digest(received)]);
      if (a !== b) throw new Error("digest mismatch");
      el("sent-hash").textContent = a;
      el("received-hash").textContent = b;
      downloadUrl = URL.createObjectURL(parcel);
      el("save").href = downloadUrl;
      show("done");
    } catch {
      show("failed");
    } finally {
      el("advance").disabled = false;
    }
  }
});
el("decline").addEventListener("click", () => { parcel = undefined; show("rejected"); });
el("reset").addEventListener("click", () => {
  if (downloadUrl) URL.revokeObjectURL(downloadUrl);
  downloadUrl = undefined;
  parcel = undefined;
  el("save").removeAttribute("href");
  show("ready");
  el("advance").focus({ preventScroll: true });
});
el("copy").addEventListener("click", async () => {
  try {
    await navigator.clipboard.writeText(el("command").textContent);
    el("copy-status").textContent = "已复制命令";
  } catch {
    const range = document.createRange();
    range.selectNodeContents(el("command"));
    const selection = window.getSelection();
    selection.removeAllRanges();
    selection.addRange(range);
    el("copy-status").textContent = "命令已选中，可使用系统复制快捷键。";
  }
});


// These are the observed outputs from the two archived synthetic runs.
const traces = {
  equal:   ["将 old\\n 替换为同长的 new\\n。", "old", "old\nnew"],
  longer:  ["将 old\\n 替换为 new\\nadditional\\n。", "old\nadditional", "old\nnew\nadditional"],
  aligned: ["读取恰好以完整首行开头的 256 KiB 窗口。这里显示输出的字节数。", "262,138 字节", "262,144 字节"]
};
el("trace-case").addEventListener("change", (event) => {
  const [input, before, after] = traces[event.target.value];
  el("trace-input").textContent = input;
  el("trace-old").textContent = before;
  el("trace-new").textContent = after;
});
