'use client';

import { useState, useEffect } from 'react';
import { motion, AnimatePresence } from 'framer-motion';
import { 
  Package, 
  TrendingUp, 
  Clock, 
  AlertCircle, 
  CheckCircle, 
  CreditCard, 
  Plus, 
  Layers, 
  MapPin, 
  RefreshCcw, 
  Calendar, 
  Eye, 
  ChevronDown, 
  ChevronUp 
} from 'lucide-react';
import { useAuthStore } from '@/store/authStore';
import { useNotificationStore } from '@/store/useNotificationStore';
import { usePortalPersonalization } from '@/hooks/usePortalPersonalization';
import { api } from '@/lib/api';
import { clientLog } from '@/lib/clientLogger';
import Link from 'next/link';
import { CustomerPageSkeleton } from '@/components/ui/Skeleton';
import ExperienceRenderer from '@/components/experience/ExperienceRenderer';
import { OrderStatusBadge } from '@/components/orders/OrderStatusBadge';
import { OrderServiceBadge } from '@/components/orders/OrderServiceBadge';

interface Order {
  id: string;
  order_number: string;
  pickup_address: string;
  dropoff_address: string;
  recipient_name: string;
  model: string;
  service_category?: string | null;
  service_code?: string | null;
  order_contract?: {
    service?: {
      category?: string | null;
      degraded?: boolean;
    } | null;
  } | null;
  service_snapshot?: {
    name?: string | null;
    service_name?: string | null;
    category?: string | null;
    service_category?: string | null;
  } | null;
  logistics_provider?: string | null;
  logistics_service_type?: string | null;
  awb_number?: string | null;
  status: string;
  distance_km: number;
  total_price_idr: number;
  created_at: string;
}

interface DashboardStats {
  active_orders: number;
  completed_orders_month: number;
  cancelled_orders_month: number;
  total_spend_month: number;
  previous_spend_month: number;
  spend_growth_percent: number;
  weekly_activity: Array<{ label: string; count: number; value: number }>;
}

export default function DashboardPage() {
  const { user } = useAuthStore();
  const { addNotification } = useNotificationStore();

  const [orders, setOrders] = useState<Order[]>([]);
  const [loading, setLoading] = useState(true);
  const [expandedOrderId, setExpandedOrderId] = useState<string | null>(null);
  const [chartMode, setChartMode] = useState<'count' | 'value'>('count');
  const [dashboardStats, setDashboardStats] = useState<DashboardStats | null>(null);
  const { preferences, recommendation, chooseMode } = usePortalPersonalization();
  const dashboardMode = recommendation.mode;

  // Load only real customer orders. Empty/error states should stay honest.
  const fetchOrders = async () => {
    try {
      const res = await api.get('/auth/web/orders?limit=5');
      if (res.data && res.data.success) {
        setOrders(res.data.orders || []);
      }
    } catch (error) {
      clientLog.error('Failed to fetch customer dashboard orders', { error });
      setOrders([]);
    } finally {
      setLoading(false);
    }
  };

  const fetchDashboardStats = async () => {
    try {
      const res = await api.get('/auth/web/dashboard/stats');
      if (res.data?.success) {
        setDashboardStats(res.data.data);
      }
    } catch (error) {
      clientLog.error('Failed to fetch customer dashboard stats', { error });
      setDashboardStats(null);
    }
  };

  useEffect(() => {
    fetchOrders();
    fetchDashboardStats();

    const interval = setInterval(() => {
      fetchOrders();
      fetchDashboardStats();
    }, 30000);

    return () => clearInterval(interval);
  }, []);

  // Format currency
  const formatIDR = (val: number) => {
    return new Intl.NumberFormat('id-ID', {
      style: 'currency',
      currency: 'IDR',
      maximumFractionDigits: 0,
    }).format(val);
  };

  // Calculate statistics
  const activeOrdersCount = dashboardStats?.active_orders ?? orders.filter((o) => o.status !== 'completed' && o.status !== 'cancelled' && o.status !== 'delivered').length;
  const completedOrdersCount = dashboardStats?.completed_orders_month ?? orders.filter((o) => o.status === 'completed' || o.status === 'delivered').length;
  const cancelledOrdersCount = dashboardStats?.cancelled_orders_month ?? orders.filter((o) => o.status === 'cancelled').length;
  const totalSpend = dashboardStats?.total_spend_month ?? orders.filter((o) => ['delivered', 'completed', 'pod_completed'].includes(o.status)).reduce((sum, order) => sum + Number(order.total_price_idr || 0), 0);

  // SVG-based custom premium Bar Chart Data
  const chartData = dashboardStats?.weekly_activity?.length ? dashboardStats.weekly_activity : [
    { label: 'W1', count: 0, value: 0 },
    { label: 'W2', count: 0, value: 0 },
    { label: 'W3', count: 0, value: 0 },
    { label: 'W4', count: 0, value: 0 },
  ];

  // Max value calculation for custom SVG heights
  const maxCountValue = Math.max(...chartData.map((d) => d.count)) || 1;
  const maxAmountValue = Math.max(...chartData.map((d) => d.value)) || 1;

  const toggleRow = (id: string) => {
    if (expandedOrderId === id) {
      setExpandedOrderId(null);
    } else {
      setExpandedOrderId(id);
    }
  };

  // Orchestration Variants
  const containerVariants = {
    hidden: { opacity: 0 },
    show: {
      opacity: 1,
      transition: {
        staggerChildren: 0.1
      }
    }
  };

  const itemVariants = {
    hidden: { opacity: 0, y: 15 },
    show: { 
      opacity: 1, 
      y: 0,
      transition: { duration: 0.4 }
    }
  };

  // Render skeletons while loading
  if (loading) {
    return <CustomerPageSkeleton />;
  }

  return (
    <div className="space-y-8 select-none">
      {/* Header section with fast actions */}
      <motion.div
        initial={{ opacity: 0, y: 15 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.4 }}
        className="flex flex-col md:flex-row md:items-center justify-between gap-6"
      >
        <div>
          <h1 className="text-3xl font-bold tracking-tight text-foreground">
            Welcome back, {user?.name || 'Customer'}
          </h1>
          <p className="text-sm text-muted-foreground mt-1">
            Pantau pengiriman paketmu secara real-time dan akurat.
          </p>
        </div>

        {/* Action Shortcuts */}
        <div className="flex flex-wrap items-center gap-3">
          <Link
            href="/orders/new"
            className="inline-flex min-h-11 items-center gap-2 px-4 py-2.5 bg-primary hover:bg-primary/90 text-on-primary font-medium text-sm rounded-xl transition-all hover:scale-[1.02] active:scale-[0.98] shadow-md shadow-primary/20 cursor-pointer select-none"
          >
            <Plus className="h-4 w-4 shrink-0" aria-hidden="true" />
            Kirim Sekarang
          </Link>
          <Link
            href="/orders/bulk"
            className="inline-flex min-h-11 items-center gap-2 px-4 py-2.5 bg-card border border-border/40 text-foreground hover:bg-muted font-medium text-sm rounded-xl transition-all hover:scale-[1.02] active:scale-[0.98] cursor-pointer shadow-sm select-none"
          >
            <Layers className="h-4 w-4 shrink-0" aria-hidden="true" />
            Kirim Massal
          </Link>
        </div>
      </motion.div>

      <ExperienceRenderer />

      {/* Dashboard Mode Selector */}
      <div className="flex flex-col items-center gap-2 mb-6">
        <div className="flex bg-muted/60 p-1 rounded-xl border border-border/40 select-none" role="group" aria-label="Mode dashboard">
          <button
            onClick={() => chooseMode('instan')}
            aria-pressed={dashboardMode === 'instan'}
            className={`min-h-11 px-6 py-2 text-sm font-medium rounded-lg transition-all cursor-pointer ${
              dashboardMode === 'instan' ? 'bg-card text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground'
            }`}
          >
            Mode Instan
          </button>
          <button
            onClick={() => chooseMode('ekspedisi')}
            aria-pressed={dashboardMode === 'ekspedisi'}
            className={`min-h-11 px-6 py-2 text-sm font-medium rounded-lg transition-all cursor-pointer ${
              dashboardMode === 'ekspedisi' ? 'bg-card text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground'
            }`}
          >
            Mode Ekspedisi
          </button>
        </div>
        <p className="text-xs text-muted-foreground text-center" data-testid="mode-recommendation">
          {recommendation.reason}
          {preferences.preferred_mode ? (
            <>
              {' '}
              <button
                onClick={() => chooseMode(null)}
                className="underline underline-offset-2 hover:text-foreground cursor-pointer"
              >
                Ikuti rekomendasi otomatis
              </button>
            </>
          ) : null}
        </p>
      </div>

      {dashboardMode === 'ekspedisi' ? (
        <motion.div
          key="ekspedisi-dashboard"
          initial={{ opacity: 0, y: 10 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: -10 }}
          className="space-y-8"
        >
          {/* Ekspedisi: COD & Financial Summary — real customer data, no demo figures */}
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-6">
            <div className="p-5 glass-card rounded-2xl flex flex-col justify-between h-36 relative overflow-hidden group">
              <div className="flex items-start justify-between z-10">
                <div>
                  <p className="text-xs font-medium text-muted-foreground">Total Order Kamu</p>
                  <p className="text-2xl font-extrabold text-foreground mt-2">{dashboardStats ? (dashboardStats.active_orders + dashboardStats.completed_orders_month + dashboardStats.cancelled_orders_month) : orders.length}</p>
                </div>
                <div className="h-10 w-10 bg-primary/10 rounded-xl flex items-center justify-center text-primary">
                  <Package className="h-5 w-5 shrink-0"  aria-hidden="true"/>
                </div>
              </div>
              <div className="text-xs font-medium text-primary mt-2 z-10">Semua order terdaftar</div>
            </div>
            
            <div className="p-5 glass-card rounded-2xl flex flex-col justify-between h-36 relative overflow-hidden group">
              <div className="flex items-start justify-between z-10">
                <div>
                  <p className="text-xs font-medium text-muted-foreground">Total Ongkir</p>
                  <p className="text-2xl font-extrabold text-foreground mt-2">{formatIDR(totalSpend)}</p>
                </div>
                <div className="h-10 w-10 bg-info-surface rounded-xl flex items-center justify-center text-info">
                  <CreditCard className="h-5 w-5 shrink-0" aria-hidden="true" />
                </div>
              </div>
              <div className="text-xs font-medium text-info mt-2 z-10">Akumulasi bulan berjalan</div>
            </div>

            <div className="p-5 glass-card rounded-2xl flex flex-col justify-between h-36 relative overflow-hidden group border-error/20">
              <div className="flex items-start justify-between z-10">
                <div>
                  <p className="text-xs font-medium text-error">Perlu Perhatian</p>
                  <p className="text-2xl font-extrabold text-foreground mt-2">{cancelledOrdersCount}</p>
                </div>
                <div className="h-10 w-10 bg-error-surface rounded-xl flex items-center justify-center text-error animate-pulse">
                  <AlertCircle className="h-5 w-5 shrink-0" aria-hidden="true" />
                </div>
              </div>
              <div className="text-xs font-medium text-error mt-2 z-10">Order dibatalkan bulan ini</div>
            </div>
          </div>

          {/* Ekspedisi: Status Pengiriman (real customer orders) */}
          <div className="glass-card rounded-2xl p-6">
            <h2 className="text-base font-bold text-foreground mb-4">Status Order Kamu</h2>
            <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
               {[
                 { label: 'Aktif', count: activeOrdersCount, color: 'text-info', bg: 'bg-info-surface' },
                 { label: 'Selesai', count: completedOrdersCount, color: 'text-success', bg: 'bg-success-surface' },
                 { label: 'Dibatalkan', count: cancelledOrdersCount, color: 'text-error', bg: 'bg-error-surface' },
                 { label: 'Total', count: dashboardStats ? (dashboardStats.active_orders + dashboardStats.completed_orders_month + dashboardStats.cancelled_orders_month) : orders.length, color: 'text-muted-foreground', bg: 'bg-muted' }
               ].map((stat, idx) => (
                 <div key={idx} className="p-4 rounded-xl border border-border/40 flex items-center justify-between">
                   <span className="text-sm font-medium text-muted-foreground">{stat.label}</span>
                   <span className={`text-lg font-bold px-3 py-1 rounded-lg ${stat.color} ${stat.bg}`}>{stat.count}</span>
                 </div>
               ))}
            </div>
          </div>
        </motion.div>
      ) : (
        <motion.div
          key="instan-dashboard"
          initial={{ opacity: 0, y: 10 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: -10 }}
          className="space-y-8"
        >
      {/* Widget Cards Grid */}
      <motion.div 
        variants={containerVariants}
        initial="hidden"
        animate="show"
        className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-6"
      >
        {/* Active Orders */}
        <motion.div
          variants={itemVariants}
          className="p-5 glass-card rounded-2xl flex flex-col justify-between h-36 relative overflow-hidden group transition-all duration-300"
        >
          <div className="flex items-start justify-between z-10">
            <div>
              <p className="text-xs font-medium text-muted-foreground">Order Aktif</p>
              <p className="text-2xl font-extrabold text-foreground mt-2">{activeOrdersCount}</p>
            </div>
            <div className="h-10 w-10 bg-primary/10 rounded-xl flex items-center justify-center text-primary group-hover:scale-105 transition-all">
              <Package className="h-5 w-5 shrink-0"  aria-hidden="true"/>
            </div>
          </div>
          <div className="text-xs font-medium text-success mt-2 z-10">
            Sedang diproses / dikirim
          </div>
        </motion.div>

        {/* Completed this month */}
        <motion.div
          variants={itemVariants}
          className="p-5 glass-card rounded-2xl flex flex-col justify-between h-36 relative overflow-hidden group transition-all duration-300"
        >
          <div className="flex items-start justify-between z-10">
            <div>
              <p className="text-xs font-medium text-muted-foreground">Selesai Bulan Ini</p>
              <p className="text-2xl font-extrabold text-foreground mt-2">{completedOrdersCount}</p>
            </div>
            <div className="h-10 w-10 bg-success-surface rounded-xl flex items-center justify-center text-success group-hover:scale-105 transition-all">
              <CheckCircle className="h-5 w-5 shrink-0" aria-hidden="true" />
            </div>
          </div>
          <div className="text-xs text-muted-foreground mt-2 z-10">
            {dashboardStats ? `${dashboardStats.spend_growth_percent >= 0 ? '+' : ''}${dashboardStats.spend_growth_percent}% belanja vs bulan lalu` : 'Menunggu data bulan berjalan'}
          </div>
        </motion.div>

        {/* Total Spend */}
        <motion.div
          variants={itemVariants}
          className="p-5 glass-card rounded-2xl flex flex-col justify-between h-36 relative overflow-hidden group transition-all duration-300"
        >
          <div className="flex items-start justify-between z-10">
            <div>
              <p className="text-xs font-medium text-muted-foreground">Total Belanja</p>
              <p className="text-xl font-extrabold text-foreground mt-2 truncate" title={formatIDR(totalSpend)}>
                {formatIDR(totalSpend)}
              </p>
            </div>
            <div className="h-10 w-10 bg-info-surface rounded-xl flex items-center justify-center text-info group-hover:scale-105 transition-all">
              <CreditCard className="h-5 w-5 shrink-0" aria-hidden="true" />
            </div>
          </div>
          <div className="text-xs text-muted-foreground mt-2 z-10">
            Akumulasi bulan berjalan
          </div>
        </motion.div>

        {/* Cancelled this month */}
        <motion.div
          variants={itemVariants}
          className="p-5 glass-card rounded-2xl flex flex-col justify-between h-36 relative overflow-hidden group transition-all duration-300"
        >
          <div className="flex items-start justify-between z-10">
            <div>
              <p className="text-xs font-medium text-muted-foreground">Dibatalkan Bulan Ini</p>
              <p className="text-2xl font-extrabold text-foreground mt-2">{cancelledOrdersCount}</p>
            </div>
            <div className="h-10 w-10 bg-error-surface rounded-xl flex items-center justify-center text-error group-hover:scale-105 transition-all">
              <AlertCircle className="h-5 w-5 shrink-0" aria-hidden="true" />
            </div>
          </div>
          <div className="text-xs text-muted-foreground mt-2 z-10">
            Berdasarkan status order aktual
          </div>
        </motion.div>
      </motion.div>

      {/* Analytics Graph & Order List Row */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-8">
        
        {/* Custom pure SVG SVG Chart Component */}
        <motion.div
          initial={{ opacity: 0, y: 15 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.4, delay: 0.5 }}
          className="lg:col-span-2 glass-card rounded-2xl p-6 flex flex-col justify-between min-h-[400px]"
        >
          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 mb-6">
            <div>
              <h2 className="text-base font-bold text-foreground">Aktivitas Kirim 30 Hari</h2>
              <p className="text-xs text-muted-foreground mt-0.5">Rincian mingguan perbandingan total order.</p>
            </div>

            {/* Toggle count vs value */}
            <div className="flex bg-muted/60 p-1 rounded-xl border border-border/40 self-start sm:self-center select-none shrink-0">
              <button
                onClick={() => setChartMode('count')}
                className={`min-h-11 px-3 py-1.5 text-xs font-medium rounded-lg transition-all cursor-pointer ${
                  chartMode === 'count' ? 'bg-card text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground'
                }`}
              >
                Order Count
              </button>
              <button
                onClick={() => setChartMode('value')}
                className={`min-h-11 px-3 py-1.5 text-xs font-medium rounded-lg transition-all cursor-pointer ${
                  chartMode === 'value' ? 'bg-card text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground'
                }`}
              >
                Order Value (Rp)
              </button>
            </div>
          </div>

          {/* SVG Custom interactive Bar Chart */}
          <div className="flex-1 w-full flex items-end justify-between px-4 pb-4 select-none min-h-[220px]">
            {chartData.map((d) => {
              const heightPercentage = chartMode === 'count' 
                ? (d.count / maxCountValue) * 100 
                : (d.value / maxAmountValue) * 100;
              return (
                <div key={d.label} className="flex flex-col items-center gap-3 w-1/5 group select-none relative">
                  {/* Tooltip on hover */}
                  <div className="absolute bottom-full mb-2 bg-card border border-border/40 px-2 py-1 rounded-lg shadow-xl text-xs opacity-0 group-hover:opacity-100 transition-opacity pointer-events-none z-30 font-mono whitespace-nowrap">
                    {chartMode === 'count' ? `${d.count} Orders` : formatIDR(d.value)}
                  </div>
                  <div className="w-12 bg-muted/30 hover:bg-muted/50 rounded-xl h-[180px] flex items-end overflow-hidden transition-all duration-300 border border-border/10 select-none">
                    <motion.div
                      initial={{ height: 0 }}
                      animate={{ height: `${heightPercentage}%` }}
                      transition={{ duration: 0.6, ease: 'easeOut' }}
                      className="w-full bg-gradient-to-t from-primary/80 to-primary rounded-t-xl group-hover:brightness-110 transition-all select-none"
                    />
                  </div>
                  <span className="text-xs font-medium text-muted-foreground select-none">
                    {d.label}
                  </span>
                </div>
              );
            })}
          </div>
        </motion.div>

        {/* Live Active Order List with Inline tracking */}
        <motion.div
          initial={{ opacity: 0, y: 15 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.4, delay: 0.6 }}
          className="glass-card rounded-2xl p-6 flex flex-col min-h-[400px] overflow-hidden"
        >
          <div className="flex items-center justify-between gap-4 mb-4 select-none">
            <div>
              <h2 className="text-base font-bold text-foreground">Order Aktif Terbaru</h2>
              <p className="text-xs text-muted-foreground mt-0.5">Real-time update 30s.</p>
            </div>
            <Link
              href="/orders"
              className="inline-flex min-h-11 items-center text-xs font-medium text-primary hover:underline select-none cursor-pointer shrink-0"
            >
              Lihat Semua
            </Link>
          </div>

          <div className="flex-1 overflow-y-auto space-y-3">
            {orders.map((order) => (
              <div
                key={order.id}
                className="p-3.5 glass-card rounded-xl hover:bg-surface-subtle dark:hover:bg-surface-subtle transition-all flex flex-col gap-2 select-none"
              >
                <div className="flex items-center justify-between">
                  <div>
                    <span className="text-xs font-bold text-foreground font-mono truncate" title={order.order_number}>
                      {order.order_number}
                    </span>
                    <p className="text-xs text-muted-foreground mt-0.5">
                      {order.recipient_name}
                    </p>
                    <OrderServiceBadge
                      compact
                      model={order.model}
                      service_category={order.service_category}
                      service_code={order.service_code}
                      order_contract={order.order_contract}
                      service_snapshot={order.service_snapshot}
                      logistics_provider={order.logistics_provider}
                      logistics_service_type={order.logistics_service_type}
                      awb_number={order.awb_number}
                    />
                  </div>
                  <button
                    onClick={() => toggleRow(order.id)}
                    className="p-1.5 rounded-lg hover:bg-muted text-muted-foreground hover:text-foreground transition-all cursor-pointer select-none"
                    title={expandedOrderId === order.id ? 'Collapse' : 'Expand Details'}
                  >
                    {expandedOrderId === order.id ? <ChevronUp className="h-4 w-4" aria-hidden="true" /> : <ChevronDown className="h-4 w-4" aria-hidden="true" />}
                  </button>
                </div>

                <div className="flex items-center justify-between border-t border-border/40 pt-2 select-none">
                  <OrderStatusBadge status={order.status} className="px-2 py-0.5" />
                  <span className="text-xs text-muted-foreground select-none">
                    {order.distance_km} km • {formatIDR(order.total_price_idr)}
                  </span>
                </div>

                <AnimatePresence>
                  {expandedOrderId === order.id && (
                    <motion.div
                      initial={{ opacity: 0, height: 0 }}
                      animate={{ opacity: 1, height: 'auto' }}
                      exit={{ opacity: 0, height: 0 }}
                      transition={{ duration: 0.2 }}
                      className="overflow-hidden border-t border-border/40 pt-3 mt-1 flex flex-col gap-2"
                    >
                      <div className="space-y-1.5">
                        <div className="flex items-start gap-2 select-none">
                          <MapPin className="h-3.5 w-3.5 shrink-0 text-primary mt-0.5" aria-hidden="true" />
                          <div>
                            <p className="text-xs font-bold text-muted-foreground select-none">Pickup Address</p>
                          <p className="text-xs text-foreground leading-relaxed truncate" title={order.pickup_address}>{order.pickup_address}</p>
                          </div>
                        </div>
                        <div className="flex items-start gap-2 select-none">
                          <MapPin className="h-3.5 w-3.5 shrink-0 text-success mt-0.5" aria-hidden="true" />
                          <div>
                            <p className="text-xs font-bold text-muted-foreground select-none">Dropoff Address</p>
                          <p className="text-xs text-foreground leading-relaxed truncate" title={order.dropoff_address}>{order.dropoff_address}</p>
                          </div>
                        </div>
                      </div>

                      <div className="h-20 w-full bg-muted/40 rounded-xl border border-border/40 flex items-center justify-center text-xs text-muted-foreground mt-1 select-none flex-col gap-1">
                        <div className="flex items-center gap-1">
                          <RefreshCcw className="h-3 w-3 text-primary" aria-hidden="true" />
                          <span>Status terakhir: <OrderStatusBadge status={order.status} className="px-1.5 py-0" /></span>
                        </div>
                        <Link href={`/orders/${order.id}`} className="font-semibold text-primary hover:underline">
                          Buka tracking real-time
                        </Link>
                      </div>
                    </motion.div>
                  )}
                </AnimatePresence>
              </div>
            ))}

            {orders.length === 0 && (
              <div className="text-center p-6 select-none">
                <p className="text-xs text-muted-foreground">Tidak ada order aktif.</p>
              </div>
            )}
          </div>
        </motion.div>

      </div>
        </motion.div>
      )}
    </div>
  );
}
