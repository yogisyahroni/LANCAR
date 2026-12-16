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

export function WalletFeesPanel({ data }: { data: SettingsData }) {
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

  return (
    <>              <motion.div 
                key="wallet"
                initial={{ opacity: 0, y: 10 }} 
                animate={{ opacity: 1, y: 0 }} 
                exit={{ opacity: 0, y: -10 }}
                className="glass-card p-10 rounded-[48px] border-border space-y-12"
              >
                {/* Withdrawal Fees */}
                <div className="space-y-8">
                  <h3 className="text-xl font-black text-foreground-muted flex items-center gap-3 tracking-tight">
                    <DollarSign className="text-primary-light" size={24} aria-hidden="true" />
                    Withdrawal Fees
                  </h3>
                  <div className="grid grid-cols-1 md:grid-cols-2 gap-10">
                    <div className="space-y-4">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Customer Withdrawal Fee (IDR)</label>
                      <div className="relative">
                        <span className="absolute left-4 top-1/2 -translate-y-1/2 text-foreground-muted font-bold">Rp</span>
                        <input 
                          type="number" 
                          aria-label="Customer Withdrawal Fee (IDR)"
                          defaultValue={getConfig('withdrawal_fee_customer', 5000)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'withdrawal_fee_customer', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 pl-12 pr-4 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                    </div>
                    <div className="space-y-4">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Courier Withdrawal Fee (IDR)</label>
                      <div className="relative">
                        <span className="absolute left-4 top-1/2 -translate-y-1/2 text-foreground-muted font-bold">Rp</span>
                        <input 
                          type="number" 
                          aria-label="Courier Withdrawal Fee (IDR)"
                          defaultValue={getConfig('withdrawal_fee_courier', 0)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'withdrawal_fee_courier', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 pl-12 pr-4 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                    </div>
                  </div>
                </div>

                {/* Topup & Service Fees */}
                <div className="pt-12 border-t border-border space-y-8">
                  <h3 className="text-xl font-black text-foreground-muted flex items-center gap-3 tracking-tight">
                    <Zap className="text-primary-light" size={24} aria-hidden="true" />
                    Top-Up & Service Fees
                  </h3>
                  <div className="grid grid-cols-1 md:grid-cols-3 gap-8">
                    <div className="space-y-3">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Top-Up Fixed Fee (IDR)</label>
                      <input 
                        aria-label="Top-Up Fixed Fee (IDR)"
                        type="number" 
                        defaultValue={getConfig('topup_fee_fixed', 1000)}
                        onBlur={(e) => updateConfigMutation.mutate({ key: 'topup_fee_fixed', value: Number(e.target.value) })}
                        className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                      />
                    </div>
                    <div className="space-y-3">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Top-Up Percentage (%)</label>
                      <input 
                        aria-label="Top-Up Percentage (%)"
                        type="number" 
                        step="0.1"
                        defaultValue={getConfig('topup_fee_percent', 0)}
                        onBlur={(e) => updateConfigMutation.mutate({ key: 'topup_fee_percent', value: Number(e.target.value) })}
                        className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                      />
                    </div>
                    <div className="space-y-3">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Direct Service Fee (IDR)</label>
                      <input 
                        aria-label="Direct Service Fee (IDR)"
                        type="number" 
                        defaultValue={getConfig('service_fee_fixed', 2000)}
                        onBlur={(e) => updateConfigMutation.mutate({ key: 'service_fee_fixed', value: Number(e.target.value) })}
                        className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                      />
                    </div>
                  </div>

                  <div className="grid grid-cols-1 md:grid-cols-3 gap-8 mt-4">
                    <div className="space-y-3">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Platform Fee (IDR)</label>
                      <input 
                        aria-label="Platform Fee (IDR)"
                        type="number" 
                        defaultValue={getConfig('platform_fee_idr', 1500)}
                        onBlur={(e) => updateConfigMutation.mutate({ key: 'platform_fee_idr', value: Number(e.target.value) })}
                        className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                      />
                    </div>
                    <div className="space-y-3">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Platform Fee Pct (%)</label>
                      <input 
                        aria-label="Platform Fee Pct (%)"
                        type="number" 
                        step="0.001"
                        defaultValue={getConfig('platform_fee_pct', 0.015)}
                        onBlur={(e) => updateConfigMutation.mutate({ key: 'platform_fee_pct', value: Number(e.target.value) })}
                        className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                      />
                    </div>
                    <div className="space-y-3">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Merchant Fee Pct (%)</label>
                      <input 
                        aria-label="Merchant Fee Pct (%)"
                        type="number" 
                        step="0.001"
                        defaultValue={getConfig('merchant_transaction_fee_pct', 0.025)}
                        onBlur={(e) => updateConfigMutation.mutate({ key: 'merchant_transaction_fee_pct', value: Number(e.target.value) })}
                        className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                      />
                    </div>
                  </div>
                </div>

                {/* Payment Gateway Fees */}
                <div className="pt-12 border-t border-border space-y-8">
                  <h3 className="text-xl font-black text-foreground-muted flex items-center gap-3 tracking-tight">
                    <DollarSign className="text-primary-light" size={24} aria-hidden="true" />
                    Payment Gateway Fees
                  </h3>
                  <div className="grid grid-cols-1 md:grid-cols-2 gap-10">
                    <div className="space-y-4">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">MDR Rate (%)</label>
                      <div className="relative">
                        <span className="absolute right-4 top-1/2 -translate-y-1/2 text-foreground-muted font-bold">%</span>
                        <input 
                          type="number" 
                          aria-label="MDR Rate (%)"
                          step="0.001"
                          defaultValue={getConfig('payment_mdr_rate', 0.007)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'payment_mdr_rate', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                    </div>
                    <div className="space-y-4">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">PPN Rate (%)</label>
                      <div className="relative">
                        <span className="absolute right-4 top-1/2 -translate-y-1/2 text-foreground-muted font-bold">%</span>
                        <input 
                          type="number" 
                          aria-label="PPN Rate (%)"
                          step="0.001"
                          defaultValue={getConfig('payment_ppn_rate', 0.11)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'payment_ppn_rate', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                    </div>
                  </div>
                </div>

                {/* Thresholds */}
                <div className="pt-12 border-t border-border space-y-8">
                  <h3 className="text-xl font-black text-foreground-muted flex items-center gap-3 tracking-tight">
                    <Shield className="text-primary-light" size={24} aria-hidden="true" />
                    Financial Thresholds
                  </h3>
                  <div className="grid grid-cols-1 md:grid-cols-3 gap-8">
                    <div className="space-y-3">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Min. Top-Up (IDR)</label>
                      <input 
                        type="number" 
                        aria-label="Min. Top-Up (IDR)"
                        defaultValue={getConfig('topup_min_amount', 10000)}
                        onBlur={(e) => updateConfigMutation.mutate({ key: 'topup_min_amount', value: Number(e.target.value) })}
                        className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                      />
                    </div>
                    <div className="space-y-3">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Min. Withdrawal (IDR)</label>
                      <input 
                        type="number" 
                        aria-label="Min. Withdrawal (IDR)"
                        defaultValue={getConfig('withdrawal_min_amount', 50000)}
                        onBlur={(e) => updateConfigMutation.mutate({ key: 'withdrawal_min_amount', value: Number(e.target.value) })}
                        className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                      />
                    </div>
                    <div className="space-y-3">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Auto Disbursement Limit</label>
                      <input 
                        type="number" 
                        aria-label="Auto Disbursement Limit"
                        defaultValue={getConfig('auto_disbursement_threshold', 1000000)}
                        onBlur={(e) => updateConfigMutation.mutate({ key: 'auto_disbursement_threshold', value: Number(e.target.value) })}
                        className="w-full bg-surface-subtle border border-border rounded-2xl py-4 px-5 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                      />
                      <p className="text-xs text-foreground-muted font-bold italic">Threshold for automated payouts.</p>
                    </div>
                  </div>
                </div>

                {/* Platform & Courier Fees — sebelumnya hanya ada di system_configs
                    tanpa permukaan admin mana pun, sehingga mengubahnya menuntut
                    insinyur dan deploy. Empat field ini menutup celah itu. */}
                <div className="pt-12 border-t border-border space-y-8">
                  <h3 className="text-xl font-black text-foreground-muted flex items-center gap-3 tracking-tight">
                    <Sliders className="text-primary-light" size={24} aria-hidden="true" />
                    Platform &amp; Courier Fees
                  </h3>
                  <div className="grid grid-cols-1 md:grid-cols-2 gap-10">
                    <div className="space-y-4">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Platform Fee Percentage (%)</label>
                      <div className="relative">
                        <span className="absolute right-4 top-1/2 -translate-y-1/2 text-foreground-muted font-bold">%</span>
                        <input
                          type="number"
                          aria-label="Platform Fee Percentage (%)"
                          step="0.01"
                          min="0"
                          max="100"
                          defaultValue={getConfig('platform_fee_pct', 1.5)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'platform_fee_pct', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 pl-5 pr-12 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                      <p className="text-xs text-foreground-muted font-bold italic">
                        Dalam persen: 1,5 berarti 1,5%. Bukan fraksi 0,015.
                      </p>
                    </div>
                    <div className="space-y-4">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Minimum Platform Fee (IDR)</label>
                      <div className="relative">
                        <span className="absolute left-4 top-1/2 -translate-y-1/2 text-foreground-muted font-bold">Rp</span>
                        <input
                          type="number"
                          aria-label="Minimum Platform Fee (IDR)"
                          min="0"
                          defaultValue={getConfig('min_platform_fee_idr', 1000)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'min_platform_fee_idr', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 pl-12 pr-4 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                      <p className="text-xs text-foreground-muted font-bold italic">Lantai biaya layanan per order.</p>
                    </div>
                    <div className="space-y-4">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Courier Payout Fee (IDR)</label>
                      <div className="relative">
                        <span className="absolute left-4 top-1/2 -translate-y-1/2 text-foreground-muted font-bold">Rp</span>
                        <input
                          type="number"
                          aria-label="Courier Payout Fee (IDR)"
                          min="0"
                          defaultValue={getConfig('courier_payout_fee_idr', 0)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'courier_payout_fee_idr', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 pl-12 pr-4 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                      <p className="text-xs text-foreground-muted font-bold italic">Potongan saat pencairan ke kurir.</p>
                    </div>
                    <div className="space-y-4">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Minimum Courier Withdrawal (IDR)</label>
                      <div className="relative">
                        <span className="absolute left-4 top-1/2 -translate-y-1/2 text-foreground-muted font-bold">Rp</span>
                        <input
                          type="number"
                          aria-label="Minimum Courier Withdrawal (IDR)"
                          min="0"
                          defaultValue={getConfig('ride_payout_min_withdrawal_idr', 50000)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'ride_payout_min_withdrawal_idr', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 pl-12 pr-4 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                      <p className="text-xs text-foreground-muted font-bold italic">Batas minimum penarikan kurir ride-hailing.</p>
                    </div>
                  </div>

                  <div className="grid grid-cols-1 md:grid-cols-2 gap-10">
                    <div className="space-y-4">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Minimum Ride Commission Floor (IDR)</label>
                      <div className="relative">
                        <span className="absolute left-4 top-1/2 -translate-y-1/2 text-foreground-muted font-bold">Rp</span>
                        <input
                          type="number"
                          aria-label="Minimum Ride Commission Floor (IDR)"
                          min="0"
                          defaultValue={getConfig('pricing_min_commission_floor_idr_ride_hailing', 0)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'pricing_min_commission_floor_idr_ride_hailing', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 pl-12 pr-4 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                      <p className="text-xs text-foreground-muted font-bold italic">
                        Lantai komisi platform untuk ride. Nol berarti tanpa lantai.
                      </p>
                    </div>
                    <div className="space-y-4">
                      <label className="text-xs font-bold text-foreground-muted tracking-wide">Incident Death Benefit (IDR)</label>
                      <div className="relative">
                        <span className="absolute left-4 top-1/2 -translate-y-1/2 text-foreground-muted font-bold">Rp</span>
                        <input
                          type="number"
                          aria-label="Incident Death Benefit (IDR)"
                          min="0"
                          defaultValue={getConfig('incident_death_benefit_idr', 1000000)}
                          onBlur={(e) => updateConfigMutation.mutate({ key: 'incident_death_benefit_idr', value: Number(e.target.value) })}
                          className="w-full bg-surface-subtle border border-border rounded-2xl py-4 pl-12 pr-4 text-foreground-muted font-black focus:outline-none focus:ring-2 focus:ring-primary/40 transition-all"
                        />
                      </div>
                      <p className="text-xs text-foreground-muted font-bold italic">
                        Santunan kematian. Nol berarti belum diatur dan wajib ditinjau manusia — bukan berarti tidak ada santunan.
                      </p>
                    </div>
                  </div>
                </div>
              </motion.div>
    </>
  );
}
