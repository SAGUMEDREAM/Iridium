// icu proxy settings block on the Harness page (manage.tsx): engine, provider, model, base URL,
// credential binding (with inline secret creation), and live connectivity test.
import { useQueryClient } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { useState } from "react";
import { api } from "./api/client";
import { useQuery } from "./api/query";
import type { CUProxyPatch, ICUProxyTestReply } from "./api/types.gen";
import { secretsQ, useSettings } from "./data";
import { t, useLang } from "./i18n";
import { Pills } from "./pills";
import { Block, Field, KEY } from "./rows";
import { errText, toast } from "./toast";
import { cn } from "./ui";

const SECRET_NAME = /^[A-Z][A-Z0-9_]{0,63}$/;
const INPUT = "h-8 min-w-0 flex-1 rounded-md g-field px-2.5 font-mono text-xs text-ink outline-none placeholder:text-ink-3 sm:max-w-72";

const DEFAULT_VLM_MODEL = "qwen/qwen4-35b-a3b";
const DEFAULT_JEV_OR_MODEL = "typesafe/jev-1.16";
const DEFAULT_JEV_TS_MODEL = "jev-latest";

function defaultModelFor(engine: string, provider: string): string {
  if (engine === "jev") return provider === "typesafe" ? DEFAULT_JEV_TS_MODEL : DEFAULT_JEV_OR_MODEL;
  return DEFAULT_VLM_MODEL;
}

export function ICUProxyBlock() {
  useLang();
  const qc = useQueryClient();
  const s = useSettings().data;
  const secrets = useQuery(secretsQ).data?.secrets ?? [];
  const cp = s?.cuProxy;

  const engine = cp?.engine || cp?.resolvedEngine || "vlm";
  const provider = cp?.provider || cp?.resolvedProvider || "openrouter";
  const secret = cp?.secret ?? "";

  const [modelVal, setModelVal] = useState(cp?.model ?? "");
  const [seenModel, setSeenModel] = useState(cp?.model);
  if (cp?.model !== seenModel) {
    setSeenModel(cp?.model);
    setModelVal(cp?.model ?? "");
  }

  const [baseUrlVal, setBaseUrlVal] = useState(cp?.baseUrl ?? "");
  const [seenBaseUrl, setSeenBaseUrl] = useState(cp?.baseUrl);
  if (cp?.baseUrl !== seenBaseUrl) {
    setSeenBaseUrl(cp?.baseUrl);
    setBaseUrlVal(cp?.baseUrl ?? "");
  }

  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testRes, setTestRes] = useState<ICUProxyTestReply | null>(null);

  const [addingSecret, setAddingSecret] = useState(false);
  const [newName, setNewName] = useState("ICU_PROXY_API_KEY");
  const [newValue, setNewValue] = useState("");
  const [storingSecret, setStoringSecret] = useState(false);

  const patch = async (p: CUProxyPatch) => {
    setSaving(true);
    setTestRes(null);
    try {
      const got = await api.putSettings({ cuProxy: p });
      qc.setQueryData(["settings"], got);
    } catch (e) {
      toast(t("err.config"), { error: true, description: errText(e) });
    } finally {
      setSaving(false);
    }
  };

  const setEngine = (next: string) => {
    if (next === engine) return;
    const p: CUProxyPatch = { engine: next };
    if (next === "jev" && provider === "openai") p.provider = "openrouter";
    if (next === "vlm" && provider === "typesafe") p.provider = "openrouter";
    void patch(p);
  };

  const setProvider = (next: string) => {
    if (next === provider) return;
    const p: CUProxyPatch = { provider: next };
    if (next !== "custom" && cp?.baseUrl) p.baseUrl = "";
    void patch(p);
  };

  const modelDirty = modelVal.trim() !== (cp?.model ?? "").trim();
  const saveModel = () => {
    if (!modelDirty || saving) return;
    void patch({ model: modelVal.trim() });
  };

  const baseUrlDirty = baseUrlVal.trim() !== (cp?.baseUrl ?? "").trim();
  const saveBaseUrl = () => {
    if (!baseUrlDirty || saving) return;
    void patch({ baseUrl: baseUrlVal.trim() });
  };

  const providerOptions =
    engine === "jev"
      ? [
          { value: "openrouter", label: "OpenRouter" },
          { value: "typesafe", label: "TypeSafe" },
          { value: "custom", label: t("icuProxy.custom") },
        ]
      : [
          { value: "openrouter", label: "OpenRouter" },
          { value: "openai", label: "OpenAI" },
          { value: "custom", label: t("icuProxy.custom") },
        ];

  const secretNames = [...new Set([...secrets.map((x) => x.name), ...(secret ? [secret] : [])])];
  const secretOptions = [{ value: "", label: t("icuProxy.auto") }, ...secretNames.map((n) => ({ value: n, label: n }))];

  const showBaseUrl = provider === "custom" || !!cp?.baseUrl || !!baseUrlVal;
  const modelPlaceholder = cp?.resolvedModel || defaultModelFor(engine, provider);

  const canStoreSecret = SECRET_NAME.test(newName) && newValue.trim().length > 0 && !storingSecret;
  const storeSecret = async () => {
    if (!canStoreSecret) return;
    setStoringSecret(true);
    try {
      await api.putSecret(newName, { value: newValue.trim(), note: "icu proxy" });
      setNewValue("");
      setAddingSecret(false);
      await qc.invalidateQueries({ queryKey: secretsQ.queryKey });
      const got = await api.putSettings({ cuProxy: { secret: newName } });
      qc.setQueryData(["settings"], got);
      setTestRes(null);
      toast(t("secrets.stored", { name: newName }));
    } catch (e) {
      toast(t("err.secret"), { error: true, description: errText(e) });
    } finally {
      setStoringSecret(false);
    }
  };

  const runTest = async () => {
    if (testing) return;
    setTesting(true);
    setTestRes(null);
    try {
      const req = {
        ...(modelDirty ? { model: modelVal.trim() } : {}),
        ...(baseUrlDirty ? { baseUrl: baseUrlVal.trim() } : {}),
      };
      const rep = await api.testICUProxy(req);
      setTestRes(rep);
    } catch (e) {
      setTestRes({ ok: false, error: errText(e) || t("icuProxy.failed") });
    } finally {
      setTesting(false);
    }
  };

  const statusEnd = (
    <span className="flex min-w-0 items-center gap-1.5 text-xs text-ink-3">
      <span className={cn("size-1.5 shrink-0 rounded-full", cp?.ready ? "bg-run" : "bg-ink-4")} aria-hidden />
      <span className={cn("shrink-0", cp?.ready ? "text-ink-2" : "text-ink-3")}>{t(cp?.ready ? "icuProxy.ready" : "icuProxy.unconfigured")}</span>
      {cp?.ready && cp.resolvedSecret && <span className="truncate font-mono text-[11px] text-ink-4">· {cp.resolvedSecret}</span>}
    </span>
  );

  return (
    <Block title="icu proxy" end={statusEnd}>
      <Field label={t("icuProxy.engine")}>
        <Pills
          wrap
          label={t("icuProxy.engine")}
          value={engine}
          onChange={setEngine}
          options={[
            { value: "vlm", label: t("icuProxy.engineVlm") },
            { value: "jev", label: t("icuProxy.engineJev") },
          ]}
        />
      </Field>

      <Field label={t("icuProxy.provider")}>
        <Pills wrap label={t("icuProxy.provider")} value={provider} onChange={setProvider} options={providerOptions} />
      </Field>

      <div className="flex flex-col gap-1.5 px-2.5 py-2 sm:flex-row sm:items-center sm:gap-3">
        <label htmlFor="icu-proxy-model" className="shrink-0 text-sm whitespace-nowrap">
          {t("icuProxy.model")}
        </label>
        <div className="flex min-w-0 flex-1 items-center gap-1.5 sm:justify-end">
          <input
            id="icu-proxy-model"
            type="text"
            value={modelVal}
            disabled={saving}
            placeholder={modelPlaceholder}
            spellCheck={false}
            onChange={(e) => setModelVal(e.target.value)}
            onBlur={saveModel}
            onKeyDown={(e) => e.key === "Enter" && saveModel()}
            className={INPUT}
          />
          {modelDirty && (
            <button
              type="button"
              disabled={saving}
              onClick={saveModel}
              className="g-press h-8 shrink-0 rounded-md bg-ink px-2.5 text-xs font-medium text-paper disabled:opacity-50"
            >
              {t("manage.save")}
            </button>
          )}
        </div>
      </div>

      {showBaseUrl && (
        <div className="flex flex-col gap-1.5 px-2.5 py-2 sm:flex-row sm:items-center sm:gap-3">
          <label htmlFor="icu-proxy-url" className="shrink-0 text-sm whitespace-nowrap">
            {t("icuProxy.baseUrl")}
          </label>
          <div className="flex min-w-0 flex-1 items-center gap-1.5 sm:justify-end">
            <input
              id="icu-proxy-url"
              type="url"
              value={baseUrlVal}
              disabled={saving}
              placeholder="https://…"
              spellCheck={false}
              onChange={(e) => setBaseUrlVal(e.target.value)}
              onBlur={saveBaseUrl}
              onKeyDown={(e) => e.key === "Enter" && saveBaseUrl()}
              className={INPUT}
            />
            {baseUrlDirty && (
              <button
                type="button"
                disabled={saving}
                onClick={saveBaseUrl}
                className="g-press h-8 shrink-0 rounded-md bg-ink px-2.5 text-xs font-medium text-paper disabled:opacity-50"
              >
                {t("manage.save")}
              </button>
            )}
          </div>
        </div>
      )}

      <Field label={t("icuProxy.secret")}>
        <Pills wrap label={t("icuProxy.secret")} value={secret} onChange={(v) => void patch({ secret: v })} options={secretOptions} />
      </Field>

      {addingSecret && (
        <form
          className="flex flex-col gap-2 px-2.5 py-2 sm:flex-row sm:items-center"
          onSubmit={(e) => {
            e.preventDefault();
            void storeSecret();
          }}
        >
          <input
            type="text"
            value={newName}
            disabled={storingSecret}
            aria-label={t("icuProxy.secretName")}
            placeholder="ICU_PROXY_API_KEY"
            spellCheck={false}
            onChange={(e) => setNewName(e.target.value.toUpperCase().replace(/[^A-Z0-9_]/g, "_"))}
            className="h-8 min-w-0 rounded-md g-field px-2.5 font-mono text-xs text-ink outline-none placeholder:text-ink-3 sm:w-44"
          />
          <input
            type="password"
            value={newValue}
            disabled={storingSecret}
            autoComplete="new-password"
            aria-label={t("icuProxy.secretValue")}
            placeholder={t("icuProxy.secretValue")}
            onChange={(e) => setNewValue(e.target.value)}
            className="h-8 min-w-0 flex-1 rounded-md g-field px-2.5 font-mono text-xs text-ink outline-none placeholder:text-ink-3"
          />
          <div className="flex shrink-0 items-center justify-end gap-1.5">
            <button
              type="submit"
              disabled={!canStoreSecret}
              className="g-press h-8 shrink-0 rounded-md bg-ink px-2.5 text-xs font-medium text-paper disabled:opacity-40"
            >
              {t("manage.save")}
            </button>
            <button
              type="button"
              disabled={storingSecret}
              onClick={() => (setAddingSecret(false), setNewValue(""))}
              className={cn(KEY, "h-8 px-2 text-xs text-ink-3")}
            >
              {t("me.cancel")}
            </button>
          </div>
        </form>
      )}

      <div className="flex flex-wrap items-center gap-2 px-2.5 pt-1.5 pb-1">
        <button
          type="button"
          onClick={() => setAddingSecret((v) => !v)}
          className={cn(KEY, "px-2 text-xs text-ink-2")}
        >
          <Plus size={13} aria-hidden />
          {t("icuProxy.addSecret")}
        </button>
        <button
          type="button"
          disabled={testing}
          onClick={() => void runTest()}
          className={cn(KEY, "px-2.5 text-xs text-ink")}
        >
          {t(testing ? "icuProxy.testing" : "icuProxy.test")}
        </button>
        {testRes && (
          <span
            role="status"
            className={cn("min-w-0 text-xs", testRes.ok ? "text-ink-2" : "text-err")}
          >
            {testRes.ok ? (
              <span className="inline-flex items-center gap-1.5 tabular-nums">
                <span className="size-1.5 shrink-0 rounded-full bg-run" aria-hidden />
                {t("icuProxy.connected", { ms: testRes.ms ?? 0 })}
              </span>
            ) : (
              testRes.error || t("icuProxy.failed")
            )}
          </span>
        )}
      </div>
    </Block>
  );
}
