import { useState } from 'react'
import {
  Settings as SettingsIcon,
  User,
  Shield,
  Users,
  Globe,
  Lock,
  Eye,
  EyeOff,
  Save,
  Trash2,
  Plus,
  History,
  Smartphone,
  Flag,
  Umbrella,
  Sliders,
  Zap,
  Cpu,
  Activity,
  DollarSign,
  Timer,
  Clock,
  ShieldAlert,
  Target,
  Loader2,
  Mail,
  X,
  Map,
  Truck,
  ChevronRight,
  CheckCircle2,
  XCircle,
  Ban,
  ShieldCheck,
  AlertTriangle,
  FileSearch,
  RefreshCw,
  Wifi,
  WifiOff,
  RotateCcw,
  KeyRound,
  Bell,
  CreditCard,
  Wallet,
  Building2,
  Banknote,
  TrendingUp,
  LineChart,
  PieChart,
} from 'lucide-react'
import { motion } from 'framer-motion'
import { cn } from '../../lib/utils'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { api } from '../../lib/api'
import { toast } from 'sonner'
import type { SettingsData } from '../useSettingsData'

export function InsurancePanel({ data }: { data: SettingsData }) {
  const {
    queryClient,
    activeTab,
    setActiveTab,
    showApiKey,
    setShowApiKey,
    activeModel,
    setActiveModel,
    isInviteModalOpen,
    setIsInviteModalOpen,
    inviteForm,
    setInviteForm,
    isFlagModalOpen,
    setIsFlagModalOpen,
    selectedFlag,
    setSelectedFlag,
    flagReason,
    setFlagReason,
    isRegisterModalOpen,
    setIsRegisterModalOpen,
    registerFlagForm,
    setRegisterFlagForm,
    tabs,
    flags,
    isLoadingFlags,
    configs,
    isLoadingConfigs,
    admins,
    isLoadingAdmins,
    healthData,
    isLoadingHealth,
    mapsProviderConfig,
    isLoadingMapsProvider,
    auditLogs,
    isLoadingLogs,
    updateFlagMutation,
    createFlagMutation,
    updateConfigMutation,
    updateMapsProviderMutation,
    emergencyDisableMaps,
    restoreOsmMaps,
    deleteAdminMutation,
    inviteAdminMutation,
    getConfig,
    visibleFlags,
    slaData,
  } = data;

  // Pesan kesalahan tabel lapisan, ditampilkan di bawah editor. Disimpan di state
  // karena textarea-nya uncontrolled: tanpa pesan yang terlihat, suntingan yang
  // ditolak tampak seperti tersimpan.
  const [tierError, setTierError] = useState<string | null>(null)

  // submitTierJson validates before sending. A malformed table that reaches the
  // server fails BPJS enrolment with an error far from the typo that caused it, so
  // it is rejected here while the operator is still looking at the field.
  const submitTierJson = (raw: string) => {
    const result = validateTiers(raw)
    if (!result.ok) {
      setTierError(result.reason)
      toast.error(`Tabel lapisan tidak disimpan: ${result.reason}`)
      return
    }
    setTierError(null)
    updateConfigMutation.mutate({ key: 'bpjstk_earnings_tiers', value: result.tiers })
  }

  return (
    <>              <motion.div 
                key="insurance"
                initial={{ opacity: 0, y: 10 }} 
                animate={{ opacity: 1, y: 0 }} 
                exit={{ opacity: 0, y: -10 }}
                className="glass-card p-10 rounded-[48px] border-border space-y-10"
              >
                <div className="space-y-8">
                  <h3 className="text-xl font-black text-foreground-muted flex items-center gap-3 tracking-tight">
                    <Umbrella className="text-primary-light" size={24} aria-hidden="true" />
                    Insurance Policy Settings
                  </h3>

                  <div className="grid grid-cols-1 md:grid-cols-2 gap-10">
                    <div className="space-y-4">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Premium Rate (%)</label>
                      <div className="relative">
                        <span className="absolute right-4 top-1/2 -translate-y-1/2 text-foreground-muted font-bold">%</span>
                        <input 
                          type="number" 
                          aria-label="Premium Rate (%)"
                          step="0.001"
                          defaultValue={getConfig('insurance_premium_rate', 0.002)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'insurance_premium_rate', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                      <p className="text-xs text-foreground-muted font-bold italic">Percentage of declared value per order.</p>
                    </div>

                    <div className="space-y-4">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Minimum Premium (IDR)</label>
                      <div className="relative">
                        <span className="absolute left-4 top-1/2 -translate-y-1/2 text-foreground-muted font-bold">Rp</span>
                        <input 
                          type="number" 
                          aria-label="Minimum Premium (IDR)"
                          defaultValue={getConfig('insurance_min_premium', 1000)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'insurance_min_premium', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 pl-12 pr-4 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                      <p className="text-xs text-foreground-muted font-bold italic">Minimum fee if rate calculation is lower.</p>
                    </div>
                  </div>

                  <div className="grid grid-cols-1 md:grid-cols-2 gap-10">
                    <div className="space-y-4">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Maximum Coverage (IDR)</label>
                      <div className="relative">
                        <span className="absolute left-4 top-1/2 -translate-y-1/2 text-foreground-muted font-bold">Rp</span>
                        <input 
                          type="number" 
                          aria-label="Maximum Coverage (IDR)"
                          defaultValue={getConfig('insurance_max_coverage_idr', 10000000)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'insurance_max_coverage_idr', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 pl-12 pr-4 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                      <p className="text-xs text-foreground-muted font-bold italic">Maximum replacement value per order.</p>
                    </div>

                    <div className="space-y-4">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Fixed Ins. Fee (IDR)</label>
                      <div className="relative">
                        <span className="absolute left-4 top-1/2 -translate-y-1/2 text-foreground-muted font-bold">Rp</span>
                        <input 
                          type="number" 
                          aria-label="Fixed Ins. Fee (IDR)"
                          defaultValue={getConfig('insurance_fee_idr', 5000)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'insurance_fee_idr', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 pl-12 pr-4 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                      <p className="text-xs text-foreground-muted font-bold italic">Flat fee added to delivery (if dynamic premium not used).</p>
                    </div>

                    <div className="space-y-4">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Insurance Provider</label>
                      <select 
                        aria-label="Insurance Provider"
                        defaultValue={getConfig('insurance_provider', 'Internal / Managed')}
                        onChange={(e) => updateConfigMutation.mutate({ key: 'insurance_provider', value: e.target.value })}
                        className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all appearance-none"
                      >
                        <option>Internal / Managed</option>
                      </select>
                      <p className="text-xs text-foreground-muted font-bold italic">Active partner for claim settlements.</p>
                    </div>
                    <div className="space-y-4">
                      {/* Nilai pertanggungan per perjalanan ride. Tanpa angka di sini,
                          jalur asuransi penumpang ride tidak pernah membuat polis:
                          0 berarti "produk belum diputuskan", dan itu defaultnya.
                          Angka awal 5.000.000 adalah keputusan bisnis, bukan hasil
                          verifikasi regulasi, dan ditandai demikian di migrasi. */}
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">
                        Passenger Insurance Declared Value per Ride (IDR)
                      </label>
                      <input
                        type="number"
                        aria-label="Passenger Insurance Declared Value per Ride (IDR)"
                        defaultValue={getConfig('ride_passenger_insurance_declared_value_idr', 5000000)}
                        onBlur={(e) => updateConfigMutation.mutate({ key: 'ride_passenger_insurance_declared_value_idr', value: Number(e.target.value) })}
                        className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                      />
                      <p className="text-xs text-foreground-muted font-bold italic">
                        0 berarti asuransi penumpang ride tidak dibuat. Angka ini keputusan bisnis, belum ditinjau regulasi.
                      </p>
                    </div>
                  </div>

                  <div className="pt-12 border-t border-border space-y-8">
                    <h3 className="text-xl font-black text-foreground-muted flex items-center gap-3 tracking-tight">
                      <Umbrella className="text-primary-light" size={24} aria-hidden="true" />
                      BPJSTK Integration Config
                    </h3>
                    <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-8">
                      <div className="space-y-3">
                        <label className="text-xs font-bold text-foreground-muted tracking-wide">Coverage (IDR)</label>
                        <input 
                          type="number" 
                          aria-label="Coverage (IDR)"
                          defaultValue={getConfig('bpjstk_coverage_idr', 50000000)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'bpjstk_coverage_idr', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                      <div className="space-y-3">
                        <label className="text-xs font-bold text-foreground-muted tracking-wide">JKK Rate (% of earnings base)</label>
                        <input
                          type="number"
                          aria-label="JKK Rate (% of earnings base)"
                          defaultValue={getConfig('bpjstk_jkk_rate_percent', 1)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'bpjstk_jkk_rate_percent', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                      <div className="space-y-3">
                        <label className="text-xs font-bold text-foreground-muted tracking-wide">JKM Contribution (IDR)</label>
                        <input
                          type="number"
                          aria-label="JKM Contribution (IDR)"
                          defaultValue={getConfig('bpjstk_jkm_contribution_idr', 6800)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'bpjstk_jkm_contribution_idr', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                      <div className="space-y-3">
                        <label className="text-xs font-bold text-foreground-muted tracking-wide">Relief (%) — PP 50/2025</label>
                        <input
                          type="number"
                          aria-label="Relief (%) — PP 50/2025"
                          defaultValue={getConfig('bpjstk_relief_percent', 50)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'bpjstk_relief_percent', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                      <div className="space-y-3">
                        <label className="text-xs font-bold text-foreground-muted tracking-wide">Earnings Base (IDR)</label>
                        <input
                          type="number"
                          aria-label="Earnings Base (IDR)"
                          defaultValue={getConfig('bpjstk_earnings_base_idr', 1200000)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'bpjstk_earnings_base_idr', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                    </div>

                    {/* Tabel lapisan dasar penghasilan BPJS. Disimpan sebagai JSON
                        array karena ia daftar, bukan satu angka. BPJS memotong
                        persentase dari DASAR LAPISAN, bukan dari upah persis —
                        itulah sebabnya penghasilan Rp1.100.000 beriuran Rp12.000
                        (dasar 1.200.000), bukan Rp11.000.

                        Divalidasi di klien sebelum dikirim supaya salah ketik JSON
                        tertolak di sini, bukan menggagalkan pendaftaran BPJS di
                        server dengan pesan yang jauh dari penyebabnya. */}
                    <div className="space-y-3 pt-4">
                      <label
                        htmlFor="bpjstk-earnings-tiers"
                        className="text-xs font-bold text-foreground-muted tracking-wide"
                      >
                        BPJS Earnings Tiers (JSON)
                      </label>
                      <textarea
                        id="bpjstk-earnings-tiers"
                        aria-label="BPJS Earnings Tiers (JSON)"
                        rows={8}
                        defaultValue={formatTiers(getConfig('bpjstk_earnings_tiers', []))}
                        onBlur={(e) => submitTierJson(e.target.value)}
                        className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 font-mono text-xs text-foreground-muted focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        placeholder='[{"min_idr":0,"max_idr":1099000,"base_idr":1000000}]'
                      />
                      <p className="text-xs text-foreground-muted font-bold italic">
                        Setiap lapisan: min_idr, max_idr (0 = terbuka ke atas), base_idr. Lapisan harus menaik dan tidak tumpang tindih.
                      </p>
                      {tierError && (
                        <p role="alert" className="text-xs font-bold text-error">
                          Tidak disimpan: {tierError}
                        </p>
                      )}
                    </div>

                    {/* Cakupan manfaat jaminan sosial. Sebelumnya hanya iuran yang
                        tersimpan; manfaat yang dijanjikan ke pengemudi tidak pernah
                        dihitung di mana pun, padahal angka inilah yang menentukan
                        eksposur perusahaan bila terjadi kematian.

                        Beasiswa adalah PLAFON TOTAL untuk maksimal 2 anak, bukan
                        per anak — mengalikannya per anak akan melipatgandakan
                        eksposur yang dicatat. */}
                    <div className="pt-6 border-t border-border space-y-6">
                      <h4 className="text-sm font-black text-foreground-muted tracking-tight">
                        BPJS Benefit Coverage
                      </h4>
                      <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-8">
                        <div className="space-y-3">
                          <label className="text-xs font-bold text-foreground-muted tracking-wide">
                            JKK Death Benefit (x wage)
                          </label>
                          <input
                            type="number"
                            aria-label="JKK Death Benefit multiplier"
                            defaultValue={getConfig('bpjstk_jkk_death_benefit_multiplier', 48)}
                            onBlur={(e) => updateConfigMutation.mutate({ key: 'bpjstk_jkk_death_benefit_multiplier', value: Number(e.target.value) })}
                            className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                          />
                        </div>
                        <div className="space-y-3">
                          <label className="text-xs font-bold text-foreground-muted tracking-wide">
                            JKM Cash Benefit (IDR)
                          </label>
                          <input
                            type="number"
                            aria-label="JKM Cash Benefit (IDR)"
                            defaultValue={getConfig('bpjstk_jkm_cash_benefit_idr', 42000000)}
                            onBlur={(e) => updateConfigMutation.mutate({ key: 'bpjstk_jkm_cash_benefit_idr', value: Number(e.target.value) })}
                            className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                          />
                        </div>
                        <div className="space-y-3">
                          <label className="text-xs font-bold text-foreground-muted tracking-wide">
                            Scholarship Cap — TOTAL (IDR)
                          </label>
                          <input
                            type="number"
                            aria-label="Scholarship Cap total (IDR)"
                            defaultValue={getConfig('bpjstk_scholarship_max_idr', 174000000)}
                            onBlur={(e) => updateConfigMutation.mutate({ key: 'bpjstk_scholarship_max_idr', value: Number(e.target.value) })}
                            className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                          />
                          <p className="text-xs text-foreground-muted font-bold italic">
                            Plafon total, bukan per anak.
                          </p>
                        </div>
                        <div className="space-y-3">
                          <label className="text-xs font-bold text-foreground-muted tracking-wide">
                            Scholarship Eligible Children
                          </label>
                          <input
                            type="number"
                            aria-label="Scholarship eligible children"
                            defaultValue={getConfig('bpjstk_scholarship_max_children', 2)}
                            onBlur={(e) => updateConfigMutation.mutate({ key: 'bpjstk_scholarship_max_children', value: Number(e.target.value) })}
                            className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                          />
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
              </motion.div>
    </>
  );
}

// formatTiers renders the tier table as readable JSON for the editor.
//
// Pretty-printed on purpose: the value is edited by hand, and a single dense line
// is where a missing comma survives review. Empty or non-array input renders as an
// empty array rather than as an error, so the field is never blank for a table
// that simply has not been seeded yet.
function formatTiers(value: unknown): string {
  if (Array.isArray(value) && value.length > 0) {
    return JSON.stringify(value, null, 2)
  }
  return '[]'
}

// validateTiers mirrors the server-side rules, so a typo is rejected in the form
// instead of surfacing later as a failed BPJS enrolment far from its cause.
//
// The rules are the ones that make the table decidable: tiers must ascend and must
// not overlap, because two tiers claiming one income means the contribution
// depends on which row is read first.
function validateTiers(raw: string): { ok: true; tiers: unknown[] } | { ok: false; reason: string } {
  let parsed: unknown
  try {
    parsed = JSON.parse(raw)
  } catch {
    return { ok: false, reason: 'JSON tidak valid' }
  }
  if (!Array.isArray(parsed) || parsed.length === 0) {
    return { ok: false, reason: 'harus berupa array dan tidak kosong' }
  }
  let previousMax: number | null = null
  for (let i = 0; i < parsed.length; i++) {
    const tier = parsed[i] as { min_idr?: number; max_idr?: number; base_idr?: number }
    if (typeof tier?.min_idr !== 'number' || typeof tier?.base_idr !== 'number') {
      return { ok: false, reason: `lapisan ${i + 1}: min_idr dan base_idr wajib berupa angka` }
    }
    if (tier.min_idr < 0 || tier.base_idr <= 0) {
      return { ok: false, reason: `lapisan ${i + 1}: min_idr tidak boleh negatif, base_idr harus positif` }
    }
    const max = typeof tier.max_idr === 'number' ? tier.max_idr : 0
    if (max !== 0 && max < tier.min_idr) {
      return { ok: false, reason: `lapisan ${i + 1}: max_idr lebih kecil dari min_idr` }
    }
    if (previousMax !== null && tier.min_idr <= previousMax) {
      return { ok: false, reason: `lapisan ${i + 1}: tumpang tindih dengan lapisan sebelumnya` }
    }
    previousMax = max === 0 ? Number.MAX_SAFE_INTEGER : max
  }
  return { ok: true, tiers: parsed }
}
