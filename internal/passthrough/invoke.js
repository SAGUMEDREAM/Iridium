// Inlined into each native extension, alongside the server's tool schemas.
import { spawn } from "node:child_process";

function callIr(command, request, signal, cwd) {
  return new Promise((resolve, reject) => {
    const child = spawn("ir", [command], { stdio: ["pipe", "pipe", "pipe"], signal, cwd });
    let out = "";
    let err = "";
    child.stdout.setEncoding("utf8");
    child.stderr.setEncoding("utf8");
    child.stdout.on("data", (d) => { out += d; });
    child.stderr.on("data", (d) => { err += d; });
    child.stdin.on("error", reject);
    child.on("error", reject);
    child.on("close", (code) => {
      if (code !== 0) {
        reject(new Error(err.trim() || `ir ${command} exited with status ${code}`));
        return;
      }
      try {
        resolve(JSON.parse(out));
      } catch (e) {
        reject(new Error(`invalid ir ${command} response: ${e}`));
      }
    });
    child.stdin.end(JSON.stringify(request));
  });
}

function callIrFile(request, signal) {
  return callIr("_file", request, signal);
}

async function callIrTool(name, args, signal, cwd) {
  const { content, isError } = await callIr("_tool", { name, arguments: args ?? {} }, signal, cwd);
  if (isError) throw new Error((content ?? []).filter((b) => b.type === "text").map((b) => b.text).join("\n"));
  return content ?? [];
}
