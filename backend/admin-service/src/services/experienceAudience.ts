// Experience audience targeting, public manifest resolution, and preview.
// Split from experienceConfig.ts (RISK-REM-R1a, docs/RISK_REMEDIATION_PLAN_2026-12-07.md).
// Zero behavior change: this module re-imports the shared core; experienceConfig.ts
// re-exports everything here so consumers and tests keep their import paths.
import { createHash } from 'crypto';
import { readDb } from '../db';
import {
  localeFallbackChain,
  resolveLocalizedContentReferences,
} from './localizedContent';
import { z } from 'zod';
import {
  ExperienceManifestError,
  ExperienceManifestCandidate,
  ExperienceManifestRecord,
  PublicExperienceManifest,
  ExperienceValidationIssue,
  ExperienceSection,
  ExperienceSurface,
  JsonObject,
  Queryable,
  compareSemanticVersions,
  EXPERIENCE_SURFACES,
  MARKET_CODE,
  LOCALE,
  SEMVER,
  identifier,
  locale,
  semver,
  targetingSchema,
  hasTargetingConstraints,
  normalizeLocale,
  manifestSelect,
  rowToManifest,
  checksumFor,
  signatureFor,
  assertPersistedManifestIntegrity,
  collectDeepLinks,
  deriveUserStatus,
  isWithinAppRange,
} from './experienceConfigCore';

export type ExperienceAudienceContext = {
  market_code: string;
  locale: string;
  app_version: string;
  user_id?: string | null;
  cohort?: string | null;
  experiment_ref?: string | null;
  experiment_assignment?: string | null;
  city_code?: string | null;
  zone_code?: string | null;
  service_usage_cohort?: string | null;
  user_status?: 'new' | 'existing' | null;
  role?: 'customer' | 'merchant' | 'courier' | null;
};

const matchesTargetList = (
  values: string[],
  actual: string | null | undefined,
  normalizeValue: (value: string) => string = (value) => value.toLowerCase(),
): boolean => values.length === 0 || Boolean(actual && values.map(normalizeValue).includes(normalizeValue(actual)));

const targetingScore = (
  targeting: z.infer<typeof targetingSchema>,
  context: ExperienceAudienceContext,
): number | null => {
  const normalizedTargeting = targetingSchema.parse(targeting);
  if (!matchesTargetList(normalizedTargeting.market_codes, context.market_code)) return null;
  if (!matchesTargetList(normalizedTargeting.city_codes, context.city_code)) return null;
  if (!matchesTargetList(normalizedTargeting.zone_codes, context.zone_code)) return null;
  if (!matchesTargetList(normalizedTargeting.locales, context.locale, normalizeLocale)) return null;
  if (!matchesTargetList(normalizedTargeting.service_usage_cohorts, context.service_usage_cohort)) return null;
  if (normalizedTargeting.user_status && normalizedTargeting.user_status !== context.user_status) return null;
  if (!matchesTargetList(normalizedTargeting.roles, context.role)) return null;
  if (!matchesTargetList(normalizedTargeting.cohorts, context.cohort)) return null;
  if (normalizedTargeting.experiment_ref && normalizedTargeting.experiment_ref !== context.experiment_ref) return null;
  if (!matchesTargetList(normalizedTargeting.experiment_assignments, context.experiment_assignment)) return null;

  return (normalizedTargeting.market_codes.length > 0 ? 1 : 0)
    + (normalizedTargeting.city_codes.length > 0 ? 2 : 0)
    + (normalizedTargeting.zone_codes.length > 0 ? 2 : 0)
    + (normalizedTargeting.locales.length > 0 ? 1 : 0)
    + (normalizedTargeting.service_usage_cohorts.length > 0 ? 2 : 0)
    + (normalizedTargeting.user_status ? 2 : 0)
    + (normalizedTargeting.roles.length > 0 ? 1 : 0)
    + (normalizedTargeting.cohorts.length > 0 ? 2 : 0)
    + (normalizedTargeting.experiment_ref ? 1 : 0)
    + (normalizedTargeting.experiment_assignments.length > 0 ? 2 : 0);
};

const rolloutBucket = (manifestId: string, userId: string): number => {
  const digest = createHash('sha256').update(`${manifestId}:${userId}`).digest('hex');
  return Number.parseInt(digest.slice(0, 8), 16) % 100;
};

const isIncludedInRollout = (candidate: ExperienceManifestCandidate, userId?: string | null): boolean => {
  const percentage = candidate.rollout_percentage ?? 100;
  if (percentage >= 100) return true;
  if (percentage <= 0 || !userId) return false;
  return rolloutBucket(candidate.manifest_id, userId) < percentage;
};

export const pickExperienceManifest = (
  candidates: ExperienceManifestCandidate[],
  request: ExperienceAudienceContext & { default_locale: string },
): PublicExperienceManifest | null => {
  const localeChain = localeFallbackChain(request.locale, request.default_locale).map(normalizeLocale);
  const ranked = candidates.flatMap((candidate) => {
    if (candidate.kill_switch_active) return [];
    if (candidate.market_code !== request.market_code) return [];
    if (candidate.rollout_stage === 'canary' && candidate.canary_cohort !== request.cohort) return [];
    if (!isIncludedInRollout(candidate, request.user_id)) return [];
    const candidateLocale = normalizeLocale(candidate.locale);
    const localeIndex = localeChain.indexOf(candidateLocale);
    const localeScore = localeIndex < 0 ? 0 : localeChain.length - localeIndex;
    if (localeScore === 0 || !isWithinAppRange(candidate, request.app_version)) return [];
    const targetScore = targetingScore(candidate.targeting, request);
    if (targetScore === null) return [];
    return [{ candidate, localeScore, targetScore: targetScore + (candidate.rollout_stage === 'canary' ? 100 : 0) }];
  });
  ranked.sort((left, right) => {
    if (right.localeScore !== left.localeScore) return right.localeScore - left.localeScore;
    if (right.targetScore !== left.targetScore) return right.targetScore - left.targetScore;
    return right.candidate.revision - left.candidate.revision;
  });
  const selected = ranked[0]?.candidate;
  if (!selected) return null;
  return {
    manifest_id: selected.manifest_id,
    schema_version: selected.schema_version,
    revision: selected.revision,
    market_code: selected.market_code,
    locale: selected.locale,
    resolved_locale: normalizeLocale(selected.locale),
    surface: selected.surface,
    min_app_version: selected.min_app_version,
    max_app_version: selected.max_app_version,
    starts_at: new Date(selected.starts_at).toISOString(),
    ends_at: selected.ends_at ? new Date(selected.ends_at).toISOString() : null,
    schedule_timezone: selected.schedule_timezone || 'UTC',
    ttl_seconds: selected.ttl_seconds,
    cache_policy: selected.cache_policy,
    sections: selected.sections,
    asset_references: selected.asset_references,
    checksum: selected.checksum,
    signature: selected.signature,
  };
};

export const resolvePublicExperienceManifest = async (request: {
  market_code: string;
  locale: string;
  surface: ExperienceSurface;
  app_version: string;
  cohort?: string | null;
  experiment_ref?: string | null;
  experiment_assignment?: string | null;
  city_code?: string | null;
  zone_code?: string | null;
  service_usage_cohort?: string | null;
  user_status?: 'new' | 'existing' | null;
  user_id?: string | null;
  role?: 'customer' | 'merchant' | 'courier' | null;
}): Promise<PublicExperienceManifest> => {
  const marketCode = String(request.market_code || '').trim().toLowerCase();
  if (!MARKET_CODE.test(marketCode)) throw new ExperienceManifestError('MARKET_CODE_REQUIRED', 400, 'market_code is required and must be valid');
  if (!LOCALE.test(request.locale)) throw new ExperienceManifestError('INVALID_EXPERIENCE_LOCALE', 400, 'locale is invalid');
  if (!EXPERIENCE_SURFACES.includes(request.surface)) throw new ExperienceManifestError('INVALID_EXPERIENCE_SURFACE', 400, 'surface is invalid');
  if (!SEMVER.test(request.app_version)) throw new ExperienceManifestError('INVALID_EXPERIENCE_APP_VERSION', 400, 'app_version is invalid');
  const normalizedAppVersion = request.app_version.replace(/^v/i, '');
  const marketResult = await readDb.query<{ default_locale: string; launch_state: string }>(
    'SELECT default_locale, launch_state FROM market_configs WHERE market_code = $1 LIMIT 1',
    [marketCode],
  );
  if (!marketResult.rows[0]) throw new ExperienceManifestError('MARKET_NOT_CONFIGURED', 404, `Market '${marketCode}' is not configured`);
  if (marketResult.rows[0].launch_state !== 'active') {
    throw new ExperienceManifestError('EXPERIENCE_MARKET_UNAVAILABLE', 503, `Market '${marketCode}' is not active`, ['market_not_active']);
  }
  const result = await readDb.query(
    `${manifestSelect}
       WHERE market_code = $1
         AND surface = $2
         AND state = 'published'
         AND kill_switch_active = FALSE
         AND starts_at <= NOW()
         AND (ends_at IS NULL OR ends_at > NOW())
       ORDER BY revision DESC
       LIMIT 500`,
    [marketCode, request.surface],
  );
  const candidates = result.rows.map((row) => rowToManifest(row));
  const userStatus = await deriveUserStatus(request, candidates);
  const selected = pickExperienceManifest(candidates, {
    market_code: marketCode,
    locale: request.locale,
    default_locale: marketResult.rows[0].default_locale,
    app_version: normalizedAppVersion,
    user_id: request.user_id ?? null,
    cohort: request.cohort ?? null,
    experiment_ref: request.experiment_ref ?? null,
    experiment_assignment: request.experiment_assignment ?? null,
    city_code: request.city_code ?? null,
    zone_code: request.zone_code ?? null,
    service_usage_cohort: request.service_usage_cohort ?? null,
    user_status: userStatus,
    role: request.role ?? null,
  });
  if (!selected) throw new ExperienceManifestError('EXPERIENCE_MANIFEST_NOT_AVAILABLE', 404, 'No published experience manifest matches this market, locale, surface and app version');
  const localized = await resolveLocalizedContentReferences({
    market_code: marketCode,
    surface: request.surface,
    requested_locale: request.locale,
    market_default_locale: marketResult.rows[0].default_locale,
    sections: selected.sections,
  });
  if (Object.keys(localized.resolved).length === 0 && localized.sections === selected.sections) return selected;

  // Dynamic copy is part of the public representation, so derive a new
  // checksum/signature from the resolved payload. The stored manifest remains
  // immutable and only contains safe references to the approved content pack.
  // Include the immutable manifest checksum so a copy response cannot be
  // detached from the signed/published manifest revision that referenced it.
  const payload = JSON.stringify({
    manifest_checksum: selected.checksum,
    sections: localized.sections,
  });
  const checksum = checksumFor(payload);
  return { ...selected, sections: localized.sections as ExperienceSection[], checksum, signature: signatureFor(checksum) };
};

const previewAudienceSchema = z.object({
  market_code: z.string().trim().toLowerCase().regex(MARKET_CODE),
  locale,
  default_locale: locale.optional(),
  app_version: semver,
  schema_version: z.coerce.number().int().min(1).max(10).default(1),
  device_preset: z.enum(['phone', 'tablet', 'desktop']).default('phone'),
  theme_mode: z.enum(['light', 'dark', 'system']).default('system'),
  user_id: identifier.nullable().optional(),
  cohort: identifier.nullable().optional(),
  experiment_ref: identifier.nullable().optional(),
  experiment_assignment: identifier.nullable().optional(),
  city_code: identifier.nullable().optional(),
  zone_code: identifier.nullable().optional(),
  service_usage_cohort: identifier.nullable().optional(),
  user_status: z.enum(['new', 'existing']).nullable().optional(),
  role: z.enum(['customer', 'merchant', 'courier']).nullable().optional(),
  at: z.coerce.date().optional(),
}).strict();

export const previewExperienceManifestAudience = (
  manifest: ExperienceManifestRecord,
  value: unknown,
): JsonObject => {
  const parsed = previewAudienceSchema.safeParse(value);
  if (!parsed.success) {
    throw new ExperienceManifestError(
      'INVALID_EXPERIENCE_PREVIEW_CONTEXT',
      400,
      parsed.error.issues.map((issue) => `${issue.path.join('.')}: ${issue.message}`).join('; '),
    );
  }
  const context = parsed.data;
  const at = context.at ?? new Date();
  const startsAt = new Date(manifest.starts_at).getTime();
  const endsAt = manifest.ends_at ? new Date(manifest.ends_at).getTime() : null;
  const withinSchedule = startsAt <= at.getTime() && (endsAt === null || at.getTime() < endsAt);
  const schemaSupported = context.schema_version >= manifest.schema_version;
  const selected = withinSchedule && schemaSupported ? pickExperienceManifest([manifest], {
    market_code: context.market_code,
    locale: context.locale,
    default_locale: context.default_locale || manifest.locale,
    app_version: context.app_version,
    user_id: context.user_id ?? null,
    cohort: context.cohort ?? null,
    experiment_ref: context.experiment_ref ?? null,
    experiment_assignment: context.experiment_assignment ?? null,
    city_code: context.city_code ?? null,
    zone_code: context.zone_code ?? null,
    service_usage_cohort: context.service_usage_cohort ?? null,
    user_status: context.user_status ?? null,
    role: context.role ?? null,
  }) : null;

  return {
    matched: Boolean(selected),
    reason: !withinSchedule
      ? 'outside_schedule'
      : !schemaSupported
        ? 'unsupported_schema_version'
        : !isWithinAppRange(manifest, context.app_version)
          ? 'unsupported_app_version'
          : selected ? 'matched' : 'audience_or_version_mismatch',
    simulated_context: {
      market_code: context.market_code,
      locale: normalizeLocale(context.locale),
      app_version: context.app_version,
      schema_version: context.schema_version,
      device_preset: context.device_preset,
      theme_mode: context.theme_mode,
      cohort: context.cohort ?? null,
      experiment_ref: context.experiment_ref ?? null,
      experiment_assignment: context.experiment_assignment ?? null,
      city_code: context.city_code ?? null,
      zone_code: context.zone_code ?? null,
      service_usage_cohort: context.service_usage_cohort ?? null,
      user_status: context.user_status ?? null,
      role: context.role ?? null,
      at: at.toISOString(),
    },
    selected_manifest: selected ? { manifest_id: selected.manifest_id, revision: selected.revision, resolved_locale: selected.resolved_locale } : null,
  };
};

export type ExperiencePreviewValidationIssue = ExperienceValidationIssue & {
  blocking: boolean;
};

export type ExperienceManifestPreviewResult = {
  impression_recorded: false;
  simulation: JsonObject;
  context: JsonObject;
  validation: {
    valid: boolean;
    issues: ExperiencePreviewValidationIssue[];
  };
  candidate: {
    manifest: PublicExperienceManifest;
    section_outcomes: Array<{ section_id: string; component: string; status: 'rendered' | 'skipped' | 'fallback'; reason?: string }>;
  } | null;
  fallback: PublicExperienceManifest | null;
  current_live: PublicExperienceManifest | null;
  diff: {
    changed_fields: string[];
    added_sections: string[];
    removed_sections: string[];
    changed_sections: string[];
    field_changes: Array<{
      field: 'content' | 'targeting' | 'schedule' | 'assets' | 'deep_links' | 'flags' | 'tokens';
      previous: unknown;
      next: unknown;
    }>;
  };
  release_summary: {
    audience: {
      mode: 'broad' | 'targeted';
      market_code: string;
      locale: string;
      dimensions: JsonObject;
    };
    schedule: {
      starts_at: string;
      ends_at: string | null;
      timezone: string;
    };
    rollout: {
      stage: 'canary' | 'public';
      canary_cohort: string | null;
      percentage: number;
    };
    affected_surfaces: ExperienceSurface[];
    blast_radius: {
      level: 'low' | 'medium' | 'high';
      reasons: string[];
    };
  };
};

const releaseSummaryFor = (manifest: ExperienceManifestRecord): ExperienceManifestPreviewResult['release_summary'] => {
  const targeted = hasTargetingConstraints(manifest.targeting);
  const percentage = manifest.rollout_percentage ?? 100;
  const reasons: string[] = [];
  if (!targeted) reasons.push('untargeted audience can reach every eligible user in the market');
  if (manifest.rollout_stage === 'public') reasons.push('public rollout stage');
  if (percentage >= 50) reasons.push(`${percentage}% rollout exposure`);
  if (manifest.surface === 'customer_android' || manifest.surface === 'customer_web') reasons.push('customer-facing surface');
  const level: 'low' | 'medium' | 'high' = !targeted || (manifest.rollout_stage === 'public' && percentage >= 50)
    ? 'high'
    : manifest.rollout_stage === 'canary' && percentage <= 10 ? 'low' : 'medium';
  return {
    audience: {
      mode: targeted ? 'targeted' : 'broad',
      market_code: manifest.market_code,
      locale: manifest.locale,
      dimensions: {
        cohorts: manifest.targeting.cohorts,
        market_codes: manifest.targeting.market_codes,
        city_codes: manifest.targeting.city_codes,
        zone_codes: manifest.targeting.zone_codes,
        locales: manifest.targeting.locales,
        service_usage_cohorts: manifest.targeting.service_usage_cohorts,
        user_status: manifest.targeting.user_status ?? null,
        roles: manifest.targeting.roles,
        experiment_ref: manifest.targeting.experiment_ref ?? null,
        experiment_assignments: manifest.targeting.experiment_assignments,
      },
    },
    schedule: {
      starts_at: manifest.starts_at,
      ends_at: manifest.ends_at,
      timezone: manifest.schedule_timezone,
    },
    rollout: {
      stage: manifest.rollout_stage,
      canary_cohort: manifest.canary_cohort,
      percentage,
    },
    affected_surfaces: [manifest.surface],
    blast_radius: { level, reasons },
  };
};

const publicManifestFromRecord = (manifest: ExperienceManifestRecord): PublicExperienceManifest => ({
  manifest_id: manifest.manifest_id,
  schema_version: manifest.schema_version,
  revision: manifest.revision,
  market_code: manifest.market_code,
  locale: manifest.locale,
  resolved_locale: normalizeLocale(manifest.locale),
  surface: manifest.surface,
  min_app_version: manifest.min_app_version,
  max_app_version: manifest.max_app_version,
  starts_at: manifest.starts_at,
  ends_at: manifest.ends_at,
  schedule_timezone: manifest.schedule_timezone || 'UTC',
  ttl_seconds: manifest.ttl_seconds,
  cache_policy: manifest.cache_policy,
  sections: manifest.sections,
  asset_references: manifest.asset_references,
  checksum: manifest.checksum,
  signature: manifest.signature,
});

const deepLinksForDiff = (sections: ExperienceSection[]): string[] => {
  const links = new Set<string>();
  sections.forEach((section) => collectDeepLinks(section.properties, links));
  return Array.from(links).sort();
};

const flagsForDiff = (manifest: ExperienceManifestRecord): JsonObject => {
  const flags: JsonObject = { kill_switch_active: manifest.kill_switch_active };
  manifest.sections.forEach((section) => {
    Object.entries(section.properties)
      .filter(([key]) => /flag|feature|enabled/i.test(key))
      .forEach(([key, value]) => { flags[`${section.id}.${key}`] = value; });
  });
  return flags;
};

const tokensForDiff = (sections: ExperienceSection[]): ExperienceSection[] =>
  sections.filter((section) => section.component === 'design_tokens');

const previewDiff = (
  current: PublicExperienceManifest | null,
  candidate: PublicExperienceManifest | null,
  currentRecord: ExperienceManifestRecord | null = null,
  candidateRecord: ExperienceManifestRecord | null = null,
): ExperienceManifestPreviewResult['diff'] => {
  const empty = { changed_fields: [], added_sections: [], removed_sections: [], changed_sections: [], field_changes: [] } as ExperienceManifestPreviewResult['diff'];
  if (!candidate) return empty;
  if (!current) {
    const fieldChanges: ExperienceManifestPreviewResult['diff']['field_changes'] = [
      { field: 'content', previous: null, next: candidate.sections },
      { field: 'schedule', previous: null, next: { starts_at: candidate.starts_at, ends_at: candidate.ends_at, timezone: candidate.schedule_timezone } },
      { field: 'assets', previous: null, next: candidate.asset_references },
      { field: 'deep_links', previous: null, next: deepLinksForDiff(candidate.sections) },
    ];
    if (candidateRecord) {
      fieldChanges.push(
        { field: 'targeting', previous: null, next: candidateRecord.targeting },
        { field: 'flags', previous: null, next: flagsForDiff(candidateRecord) },
        { field: 'tokens', previous: null, next: tokensForDiff(candidateRecord.sections) },
      );
    }
    return {
      changed_fields: ['manifest_id', 'revision', 'schema_version', 'market_code', 'locale', 'surface', 'version_range', 'schedule', 'presentation', 'content', 'targeting', 'assets', 'deep_links', 'flags', 'tokens'],
      added_sections: candidate.sections.map((section) => section.id),
      removed_sections: [],
      changed_sections: [],
      field_changes: fieldChanges,
    };
  }
  const changedFields = [
    ['schema_version', current.schema_version, candidate.schema_version],
    ['market_code', current.market_code, candidate.market_code],
    ['locale', current.locale, candidate.locale],
    ['surface', current.surface, candidate.surface],
    ['version_range', [current.min_app_version, current.max_app_version], [candidate.min_app_version, candidate.max_app_version]],
    ['schedule', [current.starts_at, current.ends_at, current.schedule_timezone], [candidate.starts_at, candidate.ends_at, candidate.schedule_timezone]],
    ['presentation', [current.ttl_seconds, current.cache_policy], [candidate.ttl_seconds, candidate.cache_policy]],
  ].filter(([, left, right]) => JSON.stringify(left) !== JSON.stringify(right)).map(([name]) => String(name));
  const currentSections = new Map(current.sections.map((section) => [section.id, section]));
  const candidateSections = new Map(candidate.sections.map((section) => [section.id, section]));
  const fieldChanges: ExperienceManifestPreviewResult['diff']['field_changes'] = [];
  const addFieldChange = (field: ExperienceManifestPreviewResult['diff']['field_changes'][number]['field'], previous: unknown, next: unknown) => {
    if (JSON.stringify(previous) === JSON.stringify(next)) return;
    fieldChanges.push({ field, previous, next });
    changedFields.push(field);
  };
  addFieldChange('content', current.sections, candidate.sections);
  if (currentRecord && candidateRecord) {
    addFieldChange('targeting', currentRecord.targeting, candidateRecord.targeting);
    addFieldChange('flags', flagsForDiff(currentRecord), flagsForDiff(candidateRecord));
    addFieldChange('tokens', tokensForDiff(currentRecord.sections), tokensForDiff(candidateRecord.sections));
  }
  addFieldChange('assets', current.asset_references, candidate.asset_references);
  addFieldChange('deep_links', deepLinksForDiff(current.sections), deepLinksForDiff(candidate.sections));
  addFieldChange('schedule', { starts_at: current.starts_at, ends_at: current.ends_at, timezone: current.schedule_timezone }, { starts_at: candidate.starts_at, ends_at: candidate.ends_at, timezone: candidate.schedule_timezone });
  return {
    changed_fields: changedFields,
    added_sections: candidate.sections.filter((section) => !currentSections.has(section.id)).map((section) => section.id),
    removed_sections: current.sections.filter((section) => !candidateSections.has(section.id)).map((section) => section.id),
    changed_sections: candidate.sections.filter((section) => {
      const previous = currentSections.get(section.id);
      return Boolean(previous && JSON.stringify(previous) !== JSON.stringify(section));
    }).map((section) => section.id),
    field_changes: fieldChanges,
  };
};

const previewValidationIssue = (error: unknown): ExperiencePreviewValidationIssue => {
  const manifestError = error instanceof ExperienceManifestError ? error : null;
  return {
    path: manifestError?.issues[0]?.path || 'manifest',
    code: manifestError?.issues[0]?.code || manifestError?.code || 'EXPERIENCE_PREVIEW_VALIDATION_FAILED',
    message: manifestError?.issues[0]?.message || (error instanceof Error ? error.message : 'Manifest validation failed'),
    blocking: true,
  };
};

export const previewExperienceManifestRevision = async (
  manifest: ExperienceManifestRecord,
  audienceValue: unknown,
  queryable: Queryable = readDb,
  liveResolver?: (request: Parameters<typeof resolvePublicExperienceManifest>[0]) => Promise<PublicExperienceManifest | null>,
): Promise<ExperienceManifestPreviewResult> => {
  const parsed = previewAudienceSchema.safeParse(audienceValue);
  if (!parsed.success) {
    throw new ExperienceManifestError(
      'INVALID_EXPERIENCE_PREVIEW_CONTEXT',
      400,
      parsed.error.issues.map((issue) => `${issue.path.join('.')}: ${issue.message}`).join('; '),
    );
  }
  const context = parsed.data;
  const simulation = previewExperienceManifestAudience(manifest, context);
  const issues: ExperiencePreviewValidationIssue[] = [];
  try {
    assertPersistedManifestIntegrity(manifest);
  } catch (error) {
    issues.push(previewValidationIssue(error));
  }
  if (hasTargetingConstraints(manifest.targeting)) {
    const fallbackResult = await queryable.query(
      `${manifestSelect}
         WHERE market_code = $1
           AND surface = $2
           AND state = 'published'
           AND kill_switch_active = FALSE
           AND id <> $3
           AND starts_at <= NOW()
           AND (ends_at IS NULL OR ends_at > NOW())
       LIMIT 500`,
      [manifest.market_code, manifest.surface, manifest.id],
    );
    const hasFallback = fallbackResult.rows.some((row) => !hasTargetingConstraints(rowToManifest(row).targeting));
    if (!hasFallback) {
      issues.push({
        path: 'targeting',
        code: 'EXPERIENCE_FALLBACK_REQUIRED',
        message: 'At least one active untargeted fallback audience is required before publishing a targeted manifest',
        blocking: true,
      });
    }
  }

  const liveRequest: Parameters<typeof resolvePublicExperienceManifest>[0] = {
      market_code: context.market_code,
      locale: context.locale,
      surface: manifest.surface,
      app_version: context.app_version,
      cohort: context.cohort ?? null,
      experiment_ref: context.experiment_ref ?? null,
      experiment_assignment: context.experiment_assignment ?? null,
      city_code: context.city_code ?? null,
      zone_code: context.zone_code ?? null,
      service_usage_cohort: context.service_usage_cohort ?? null,
      user_status: context.user_status ?? null,
      role: context.role ?? null,
    };
  let currentLive: PublicExperienceManifest | null = null;
  if (liveResolver) {
    currentLive = await liveResolver(liveRequest);
  } else {
    try {
      currentLive = await resolvePublicExperienceManifest(liveRequest);
    } catch (error) {
      if (!(error instanceof ExperienceManifestError) || ![404, 503].includes(error.status)) throw error;
    }
  }

  let candidateManifest = simulation.matched ? publicManifestFromRecord(manifest) : null;
  if (candidateManifest) {
    const localized = await resolveLocalizedContentReferences({
      market_code: context.market_code,
      surface: manifest.surface,
      requested_locale: context.locale,
      market_default_locale: context.default_locale || manifest.locale,
      sections: candidateManifest.sections,
    });
    candidateManifest = { ...candidateManifest, sections: localized.sections as ExperienceSection[] };
  }
  const fallback = simulation.matched ? null : currentLive;
  let currentRecord: ExperienceManifestRecord | null = null;
  if (simulation.matched && currentLive) {
    const currentResult = await queryable.query(
      `${manifestSelect} WHERE manifest_id = $1 AND revision = $2 LIMIT 1`,
      [currentLive.manifest_id, currentLive.revision],
    );
    currentRecord = currentResult.rows[0] ? rowToManifest(currentResult.rows[0]) : null;
  }
  const sectionOutcomes = manifest.sections.map((section) => ({
    section_id: section.id,
    component: section.component,
    status: simulation.matched ? 'rendered' as const : fallback ? 'fallback' as const : 'skipped' as const,
    ...(simulation.matched ? {} : { reason: typeof simulation.reason === 'string' ? simulation.reason : undefined }),
  }));
  return {
    impression_recorded: false,
    simulation,
    context: simulation.simulated_context as JsonObject,
    validation: { valid: issues.every((issue) => !issue.blocking), issues },
    candidate: candidateManifest ? { manifest: candidateManifest, section_outcomes: sectionOutcomes } : null,
    fallback,
    current_live: currentLive,
    diff: previewDiff(currentLive, candidateManifest, currentRecord, manifest),
    release_summary: releaseSummaryFor(manifest),
  };
};

export const getExperienceCacheControl = (manifest: PublicExperienceManifest): string => {
  if (manifest.cache_policy === 'no-store') return 'no-store';
  const visibility = manifest.cache_policy === 'public' ? 'public' : 'private';
  return `${visibility}, max-age=${manifest.ttl_seconds}, stale-while-revalidate=300`;
};
