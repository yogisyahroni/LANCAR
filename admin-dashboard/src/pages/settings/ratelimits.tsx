import { useEffect, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { AlertTriangle, Loader2, RefreshCw, Save, ShieldCheck } from 'lucide-react';
import { api } from '../../lib/api';
import { useAuthStore } from '../../store/useAuthStore';
import type { SettingsData } from '../useSettingsData';
import {
  canEditRateLimits,
  extractConfigNumber,
  filterRateLimitConfigs,
  formatConfigValue,
  rateLimitBoundsText,
  rateLimitDescription,
  rateLimitLabel,
  validateRateLimitInput,
  type RateLimitConfigRow,
} from './rateLimitRules';

const errorMessageOf = (error: unknown): string => {
  if (error instanceof Error && error.message) return error.message;
  return 'Could not load rate limits.';
};

const inputIdFor = (key: string) => `rate-limit-${key.replace(/[^a-zA-Z0-9_-]/g, '-')}`;

function RateLimitRow({
  row,
  canEdit,
  onSave,
}: {
  row: RateLimitConfigRow;
  canEdit: boolean;
  onSave: (key: string, value: number) => Promise<void>;
}) {
  const current = extractConfigNumber(row.value);
  const currentText = formatConfigValue(row.value);
  const [draft, setDraft] = useState(currentText);
  const [touched, setTouched] = useState(false);
  const [saving, setSaving] = useState(false);
  const [serverError, setServerError] = useState<string | null>(null);

  useEffect(() => {
    setDraft(formatConfigValue(row.value));
    setTouched(false);
    setServerError(null);
  }, [row.key, row.value]);

  const validation = validateRateLimitInput(draft, row.bounds);
  const validationMessage = touched && !validation.ok ? validation.error : null;
  const dirty = draft.trim() !== currentText || (validation.ok && validation.value !== current);
  const inputId = inputIdFor(row.key);
  const errorId = `${inputId}-error`;
  const hasError = Boolean(validationMessage || serverError);

  const handleSave = async () => {
    setTouched(true);
    setServerError(null);
    if (!validation.ok) return;
    setSaving(true);
    try {
      await onSave(row.key, validation.value);
      setTouched(false);
    } catch (error: unknown) {
      const candidate = error as { response?: { data?: { error?: string } }; message?: string };
      setServerError(
        candidate.response?.data?.error || candidate.message || 'Could not save this limit. Try again.',
      );
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="rounded-3xl border border-border bg-surface-subtle/40 p-5 space-y-4">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
        <div className="space-y-1">
          <label htmlFor={inputId} className="block text-sm font-bold text-foreground">
            {rateLimitLabel(row)}
          </label>
          <p className="text-sm text-foreground-muted">{rateLimitDescription(row)}</p>
          <p className="text-xs font-mono text-foreground-muted break-all">{row.key}</p>
        </div>
        <span className="inline-flex min-h-8 shrink-0 items-center rounded-full bg-surface px-3 py-1 text-xs font-bold text-foreground-muted">
          {rateLimitBoundsText(row.bounds)}
        </span>
      </div>
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start">
        <div className="flex-1 space-y-2">
          <input
            id={inputId}
            type="number"
            inputMode="numeric"
            step={1}
            min={row.bounds?.min}
            max={row.bounds?.max}
            value={draft}
            disabled={!canEdit || saving}
            onChange={(event) => {
              setDraft(event.target.value);
              setTouched(true);
              setServerError(null);
            }}
            aria-label={rateLimitLabel(row)}
            aria-invalid={hasError ? true : undefined}
            aria-describedby={hasError ? errorId : undefined}
            className="min-h-11 w-full rounded-2xl border border-border bg-surface px-4 py-2 font-bold text-foreground focus:outline-none focus:ring-2 focus:ring-primary/50 disabled:cursor-not-allowed disabled:opacity-60"
          />
          {hasError && (
            <p id={errorId} role="alert" className="text-sm font-semibold text-error">
              {serverError || validationMessage}
            </p>
          )}
        </div>
        {canEdit && (
          <button
            type="button"
            onClick={handleSave}
            disabled={saving || !dirty || !validation.ok}
            className="inline-flex min-h-11 items-center justify-center gap-2 rounded-2xl bg-primary px-5 py-2 text-sm font-bold text-on-primary transition hover:opacity-90 focus:outline-none focus:ring-2 focus:ring-primary/50 disabled:cursor-not-allowed disabled:opacity-60"
          >
            {saving ? (
              <Loader2 size={16} className="animate-spin" aria-hidden="true" />
            ) : (
              <Save size={16} aria-hidden="true" />
            )}
            {saving ? 'Saving...' : 'Save'}
          </button>
        )}
      </div>
    </div>
  );
}

export function RateLimitsPanel({ data }: { data: SettingsData }) {
  const role = useAuthStore((state) => state.user?.role ?? null);
  const canEdit = canEditRateLimits(role);
  const { data: configs = [], isLoading, isError, error, refetch, isFetching } = useQuery<RateLimitConfigRow[]>({
    queryKey: ['system-configs'],
    queryFn: async () => (await api.get('/admin/settings')).data,
  });
  const rows = filterRateLimitConfigs(Array.isArray(configs) ? configs : []);
  const retry = () => {
    void refetch();
  };
  const handleSave = async (key: string, value: number) => {
    await data.updateConfigMutation.mutateAsync({ key, value });
  };

  return (
    <div className="glass-card rounded-[32px] border border-border p-6 sm:p-8 space-y-6">
      <div className="space-y-2">
        <h2 className="flex items-center gap-3 text-xl font-black tracking-tight text-foreground-muted">
          <ShieldCheck className="text-primary-light" size={24} aria-hidden="true" />
          Rate Limits
        </h2>
        <p className="text-sm text-foreground-muted">
          Tune request limits for order creation, proof uploads, KTP uploads, and public tracking.
          Changes apply without restarting services.
        </p>
      </div>

      {!canEdit && (
        <div role="status" className="rounded-2xl border border-border bg-surface-subtle p-4 text-sm text-foreground-muted">
          You have read-only access to rate limits. Only super admins, admins, and operations admins can save changes.
        </div>
      )}

      {isLoading && (
        <div role="status" className="flex min-h-11 items-center gap-3 text-sm font-semibold text-foreground-muted">
          <Loader2 size={18} className="animate-spin" aria-hidden="true" />
          Loading rate limits...
        </div>
      )}

      {!isLoading && isError && (
        <div role="alert" className="space-y-3 rounded-2xl border border-error/40 bg-error-surface p-4 text-sm text-foreground">
          <div className="flex items-start gap-3">
            <AlertTriangle size={20} className="mt-0.5 shrink-0 text-error" aria-hidden="true" />
            <div>
              <p className="font-bold">Could not load rate limits</p>
              <p className="text-foreground-muted">{errorMessageOf(error)}</p>
            </div>
          </div>
          <button
            type="button"
            onClick={retry}
            disabled={isFetching}
            className="inline-flex min-h-11 items-center gap-2 rounded-2xl border border-border bg-surface px-4 py-2 font-bold text-foreground focus:outline-none focus:ring-2 focus:ring-primary/50 disabled:opacity-60"
          >
            <RefreshCw size={16} className={isFetching ? 'animate-spin' : ''} aria-hidden="true" />
            {isFetching ? 'Retrying...' : 'Retry'}
          </button>
        </div>
      )}

      {!isLoading && !isError && rows.length === 0 && (
        <div role="status" className="space-y-3 rounded-2xl border border-border bg-surface-subtle p-4 text-sm text-foreground-muted">
          <p>No rate limit settings found. Apply the rate limit config migration or seed data, then retry.</p>
          <button
            type="button"
            onClick={retry}
            disabled={isFetching}
            className="inline-flex min-h-11 items-center gap-2 rounded-2xl border border-border bg-surface px-4 py-2 font-bold text-foreground focus:outline-none focus:ring-2 focus:ring-primary/50 disabled:opacity-60"
          >
            <RefreshCw size={16} className={isFetching ? 'animate-spin' : ''} aria-hidden="true" />
            {isFetching ? 'Retrying...' : 'Retry'}
          </button>
        </div>
      )}

      {!isLoading && !isError && rows.length > 0 && (
        <div className="space-y-4">
          <p className="text-xs font-semibold text-foreground-muted">
            Showing {rows.length} rate limit settings. Values are whole numbers inside the stated bounds.
          </p>
          {rows.map((row) => (
            <RateLimitRow key={row.key} row={row} canEdit={canEdit} onSave={handleSave} />
          ))}
        </div>
      )}
    </div>
  );
}
