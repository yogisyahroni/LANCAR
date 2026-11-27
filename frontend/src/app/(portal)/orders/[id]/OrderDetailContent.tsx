import { RouteSnapshotPanel } from "./RouteSnapshotPanel";
import { DisputeModal } from "@/components/orders/DisputeModal";
import {
  ArrowLeft,
  Share2,
  Download,
  AlertTriangle,
  Loader2,
  RefreshCw,
  X,
  CheckCircle2,
  Sparkles,
  Send,
  ImageIcon,
  FileSignature,
  MessageSquare,
  ShieldAlert,
} from "lucide-react";
import { motion, AnimatePresence } from "framer-motion";
import Link from "next/link";
import { Skeleton } from "@/components/ui/Skeleton";
import { FocusTrap } from "@/components/a11y/FocusTrap";
import { OrderPriceBreakdown } from "@/components/orders/OrderPriceBreakdown";
import { OrderServiceBadge } from "@/components/orders/OrderServiceBadge";
import { OrderStatusBadge } from "@/components/orders/OrderStatusBadge";
import { CarrierStatusBadge } from "@/components/orders/CarrierStatusBadge";
import { presentCarrierStatus } from "@/lib/carrierStatusPresentation";
import { uploadSrcSet } from "@/lib/publicMedia";

type OrderDetailContentProps = {
  order: any;
  tracking: any;
  events: any;
  carrierEvents: any;
  proofs: any;
  proofGroups: any;
  serviceProofs: any;
  serviceReportNotes: any;
  foodItems: any;
  packageCount: any;
  packageDetails: any;
  activePhoto: any;
  isDisputeModalOpen: any;
  showCancelModal: any;
  cancellingOrder: any;
  retryingMatching: any;
  sharingTracking: any;
  uploading: any;
  loading: any;
  trackingError: any;
  chatMessages: any;
  chatInput: any;
  chatsLoading: any;
  fileInputRef: any;
  chatScrollRef: any;
  selectedFile: any;
  previewImage: any;
  id: any;
  uploadUrl: any;
  formatDate: any;
  formatPrice: any;
  formatTrackingTime: any;
  addNotification: any;
  handleCreatePublicTrackingLink: any;
  handleDownloadResi: any;
  handleReportIssue: any;
  handleReportSafety: any;
  handleTriggerSafetySOS: any;
  safetyCenter: any;
  safetyActionPending: any;
  safetyActionMessage: any;
  handleRetryMatching: any;
  handleCancelOrder: any;
  handleSendMessage: any;
  handleFileUpload: any;
  handlePaste: any;
  setShowCancelModal: any;
  setActivePhoto: any;
  setIsDisputeModalOpen: any;
  setChatInput: any;
  setSelectedFile: any;
  setPreviewImage: any;
  api: any;
  cn: any;
  formatTime: any;
  Calendar: any;
  hasPackageDetails: any;
  MapPin: any;
  Navigation: any;
  Package: any;
  packageHeight: any;
  packageLength: any;
  packageWeight: any;
  packageWidth: any;
  Phone: any;
  Truck: any;
  UtensilsCrossed: any;
};

export function OrderDetailContent({
  order,
  tracking,
  events,
  carrierEvents,
  proofs,
  proofGroups,
  serviceProofs,
  serviceReportNotes,
  foodItems,
  packageCount,
  packageDetails,
  activePhoto,
  isDisputeModalOpen,
  showCancelModal,
  cancellingOrder,
  retryingMatching,
  sharingTracking,
  uploading,
  loading,
  trackingError,
  chatMessages,
  chatInput,
  chatsLoading,
  fileInputRef,
  chatScrollRef,
  selectedFile,
  previewImage,
  id,
  uploadUrl,
  formatDate,
  formatPrice,
  formatTrackingTime,
  addNotification,
  handleCreatePublicTrackingLink,
  handleDownloadResi,
  handleReportIssue,
  handleReportSafety,
  handleTriggerSafetySOS,
  safetyCenter,
  safetyActionPending,
  safetyActionMessage,
  handleRetryMatching,
  handleCancelOrder,
  handleSendMessage,
  handleFileUpload,
  handlePaste,
  setShowCancelModal,
  setActivePhoto,
  setIsDisputeModalOpen,
  setChatInput,
  setSelectedFile,
  setPreviewImage,
  api,
  cn,
  formatTime,
  Calendar,
  hasPackageDetails,
  MapPin,
  Navigation,
  Package,
  packageHeight,
  packageLength,
  packageWeight,
  packageWidth,
  Phone,
  Truck,
  UtensilsCrossed,
}: OrderDetailContentProps) {
  return (
    <div className="max-w-7xl mx-auto space-y-8 animate-in fade-in duration-300">
      {/* Premium Header/Navigation */}
      <div className="flex flex-col md:flex-row md:items-center md:justify-between gap-6">
        <div className="space-y-1">
          <Link
            href="/orders"
            className="inline-flex items-center gap-2 text-sm font-semibold text-muted-foreground hover:text-foreground transition duration-200"
          >
            <ArrowLeft className="h-4 w-4" aria-hidden="true" /> Kembali ke
            Daftar Order
          </Link>
          <div className="flex items-center gap-3 pt-1">
            <h1 className="text-2xl md:text-3xl font-extrabold tracking-tight bg-gradient-to-r from-foreground/20 via-foreground/20 to-foreground/20 bg-clip-text text-transparent">
              Detail Order {order.order_number}
            </h1>
            <OrderStatusBadge status={order.status} />
          </div>
          <p className="text-muted-foreground text-sm">
            Waktu booking: {formatDate(order.created_at)}
          </p>
        </div>
        <div className="flex items-center gap-3">
          {order.status.toLowerCase() !== "cancelled" && (
            <>
              <button
                onClick={handleCreatePublicTrackingLink}
                disabled={sharingTracking || !order.courier_name}
                className="px-4 py-2.5 bg-primary/10 hover:bg-primary/20 disabled:opacity-60 disabled:hover:bg-primary/10 border border-primary/20 text-primary rounded-xl text-sm font-medium transition duration-200 flex items-center gap-2"
              >
                {sharingTracking ? (
                  <Loader2
                    className="h-4 w-4 animate-spin"
                    aria-hidden="true"
                  />
                ) : (
                  <Share2 className="h-4 w-4" aria-hidden="true" />
                )}
                Bagikan Tracking
              </button>
              <button
                onClick={handleDownloadResi}
                className="px-4 py-2.5 bg-surface-subtle hover:bg-surface-subtle border border-border text-foreground rounded-xl text-sm font-medium transition duration-200 flex items-center gap-2"
              >
                <Download className="h-4 w-4" aria-hidden="true" /> Download
                Resi
              </button>
            </>
          )}
          <button
            onClick={handleReportIssue}
            className="px-4 py-2.5 bg-error-surface hover:bg-error-surface text-error border border-error rounded-xl text-sm font-medium transition duration-200 flex items-center gap-2"
          >
            <AlertTriangle className="h-4 w-4" aria-hidden="true" />{" "}
            {order.service_category === "on_demand"
              ? "Bantuan & Laporkan Masalah"
              : "Laporkan Masalah"}
          </button>
        </div>
      </div>

      {safetyCenter ? (
        <section aria-labelledby="customer-safety-center-title" className="rounded-2xl border-2 border-error/40 bg-error-surface p-5 shadow-sm">
          <div className="flex flex-col gap-4 md:flex-row md:items-start md:justify-between">
            <div className="flex gap-3">
              <ShieldAlert className="mt-0.5 h-6 w-6 shrink-0 text-error" aria-hidden="true" />
              <div>
                <h2 id="customer-safety-center-title" className="text-lg font-extrabold text-foreground">Safety Center</h2>
                <p className="mt-1 text-sm text-muted-foreground">Tetap tersedia selama order aktif. Tindakan ini tidak bergantung pada konten promosi.</p>
                <p className="mt-2 text-xs text-muted-foreground">Laporan keselamatan membuat insiden terpisah dan tidak mengubah status order secara diam-diam.</p>
              </div>
            </div>
            <div className="flex w-full flex-col gap-2 md:w-auto md:min-w-64">
              <label htmlFor="customer-safety-note" className="text-xs font-bold text-foreground">Jelaskan situasi</label>
              <textarea id="customer-safety-note" rows={2} maxLength={500} placeholder="Contoh: lokasi pickup terasa tidak aman" className="w-full rounded-xl border border-border bg-background px-3 py-2 text-sm text-foreground outline-none focus:ring-2 focus:ring-error" />
              <button type="button" disabled={safetyActionPending} onClick={(event) => handleReportSafety((event.currentTarget.parentElement?.querySelector('textarea') as HTMLTextAreaElement)?.value || '')} className="rounded-xl border border-error bg-background px-4 py-2 text-sm font-bold text-error disabled:cursor-not-allowed disabled:opacity-60">{safetyActionPending ? 'Mengirim...' : 'Laporkan isu keselamatan'}</button>
              <button type="button" disabled={safetyActionPending} onClick={handleTriggerSafetySOS} className="rounded-xl bg-error px-4 py-2 text-sm font-extrabold text-on-error disabled:cursor-not-allowed disabled:opacity-60">SOS / eskalasi darurat</button>
            </div>
          </div>
          <div className="mt-4 rounded-xl border border-error/30 bg-background/70 p-3 text-xs text-muted-foreground">
            {safetyCenter.policy?.sos?.configured ? safetyCenter.policy.sos.consequence : 'Vendor darurat market belum dikonfigurasi. SOS hanya mencatat insiden dan menampilkan jalur bantuan resmi; tidak ada respons vendor yang diklaim.'}
          </div>
          {safetyActionMessage ? <p role="status" className="mt-3 text-sm font-semibold text-foreground">{safetyActionMessage}</p> : null}
        </section>
      ) : null}

      {/* No Courier Found Action Banner */}
      {order.status.toLowerCase() === "no_courier_found" && (
        <motion.div
          initial={{ opacity: 0, y: -10 }}
          animate={{ opacity: 1, y: 0 }}
          className="relative overflow-hidden rounded-2xl border border-accent bg-gradient-to-br from-accent via-warning to-background p-6 shadow-xl backdrop-blur-md"
        >
          <div className="absolute -right-10 -top-10 h-40 w-40 rounded-full bg-accent-surface blur-3xl" />
          <div className="relative z-10 flex flex-col md:flex-row md:items-center justify-between gap-6">
            <div className="flex items-start gap-4">
              <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl bg-accent-surface border border-accent text-accent">
                <AlertTriangle
                  className="h-6 w-6 animate-pulse"
                  aria-hidden="true"
                />
              </div>
              <div className="space-y-1">
                <h2 className="text-lg font-bold tracking-tight text-foreground flex items-center gap-2">
                  Belum Ada Kurir Ditemukan
                  <OrderStatusBadge status="no_courier_found" className="px-2.5 py-0.5" />
                </h2>
                <p className="text-sm text-muted-foreground max-w-2xl">
                  Pencarian otomatis telah selesai namun belum ada mitra kurir
                  di sekitar area pick up yang menerima pesanan Anda. Anda dapat
                  memulai ulang pencarian kurir sekarang atau membatalkan
                  pesanan dengan pengembalian dana (refund) 100% secara
                  otomatis.
                </p>
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-3 shrink-0">
              <button
                onClick={handleRetryMatching}
                disabled={retryingMatching || cancellingOrder}
                className="px-5 py-2.5 bg-gradient-to-r from-accent to-warning hover:from-accent hover:to-warning disabled:opacity-60 text-foreground rounded-xl text-sm font-semibold transition duration-200 flex items-center gap-2 shadow-lg shadow-accent active:scale-[0.98]"
              >
                {retryingMatching ? (
                  <Loader2
                    className="h-4 w-4 animate-spin"
                    aria-hidden="true"
                  />
                ) : (
                  <RefreshCw className="h-4 w-4" aria-hidden="true" />
                )}
                Coba Cari Kurir Lagi
              </button>
              <button
                onClick={() => setShowCancelModal(true)}
                disabled={retryingMatching || cancellingOrder}
                className="px-5 py-2.5 bg-error-surface hover:bg-error-surface disabled:opacity-60 border border-error text-error rounded-xl text-sm font-semibold transition duration-200 flex items-center gap-2 active:scale-[0.98]"
              >
                Batalkan & Ajukan Refund
              </button>
            </div>
          </div>
        </motion.div>
      )}

      {/* Main 2 Column Grid */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-8">
        {/* Left Tracking Column (Map) */}
        <div className="col-span-1 lg:col-span-5 space-y-6">
          <div className="relative aspect-square md:aspect-[4/3] lg:aspect-auto lg:h-[620px] bg-card/40 backdrop-blur-md border border-border rounded-2xl shadow-sm overflow-hidden flex flex-col justify-between">
            {/* Elegant Header Layer on top of map */}
            <div className="absolute top-4 left-4 right-4 z-10 flex items-center justify-between p-3.5 bg-background/80 backdrop-blur-md rounded-xl border border-border select-none shadow-lg">
              <div className="flex items-center gap-3">
                <Navigation
                  aria-hidden="true"
                  className={cn(
                    "h-5 w-5",
                    order.status.toLowerCase() === "cancelled"
                      ? "text-foreground-muted"
                      : "text-primary animate-pulse",
                  )}
                />
                <div>
                  <p className="text-xs text-muted-foreground leading-tight uppercase font-bold tracking-wider">
                    {order.status.toLowerCase() === "cancelled"
                      ? "Status Pelacakan"
                      : "Live tracking"}
                  </p>
                  <p className="text-sm font-bold text-foreground">
                    {order.status.toLowerCase() === "cancelled"
                      ? "Dibatalkan"
                      : tracking?.location_stale
                        ? "Posisi terakhir"
                        : tracking?.eta ||
                          (tracking?.location
                            ? "Lokasi kurir aktif"
                            : "Menunggu lokasi kurir")}
                  </p>
                </div>
              </div>
              <span
                className={cn(
                  "h-2 w-2 rounded-full",
                  order.status.toLowerCase() === "cancelled"
                    ? "bg-surface-subtle"
                    : tracking?.location_stale
                      ? "bg-warning"
                      : tracking?.location
                        ? "bg-success animate-ping"
                        : "bg-warning",
                )}
              />
            </div>

            {/* Premium Dynamic/Interactive Visual Map View or High Quality Simulated view */}
            <div className="flex-1 bg-background p-6 flex flex-col justify-center items-center space-y-4 select-none relative overflow-hidden">
              {/* Map Grid Pattern */}
              <div className="absolute inset-0 bg-[linear-gradient(to_right,#ffffff08_1px,transparent_1px),linear-gradient(to_bottom,#ffffff08_1px,transparent_1px)] bg-[size:24px_24px]" />
              <div className="absolute inset-0 bg-gradient-to-br from-info via-transparent to-info" />

              <Navigation
                aria-hidden="true"
                className="h-10 w-10 text-primary/50 relative z-10"
              />
              <div className="text-center space-y-1 relative z-10">
                <h2 className="font-bold text-foreground tracking-tight">
                  {order.status.toLowerCase() === "cancelled"
                    ? "Peta Pengiriman (Dibatalkan)"
                    : "Peta Pengiriman"}
                </h2>
                <p className="text-xs text-muted-foreground max-w-xs mx-auto">
                  {order.status.toLowerCase() === "cancelled"
                    ? "Pesanan dibatalkan. Tracking dihentikan."
                    : tracking?.location_stale
                      ? `Posisi terakhir diperbarui ${formatTrackingTime(tracking.location?.timestamp)}. Menunggu update GPS baru.`
                      : tracking?.location
                        ? `Update terakhir ${formatTrackingTime(tracking.location.timestamp)}`
                        : trackingError ||
                          "Lokasi kurir otomatis muncul setelah pekerjaan diterima dan tracking aktif."}
                </p>
              </div>

              <div className="w-full max-w-xs bg-surface-raised p-4 border border-border rounded-xl space-y-3.5 relative z-10">
                {tracking?.location &&
                  order.status.toLowerCase() !== "cancelled" && (
                    <>
                      <div className="flex items-start gap-3">
                        <Truck
                          aria-hidden="true"
                          className="h-5 w-5 text-primary flex-shrink-0 mt-0.5"
                        />
                        <div>
                          <p className="text-xs font-bold uppercase tracking-wider text-foreground">
                            Posisi kurir
                          </p>
                          <p className="text-xs text-foreground max-w-[220px] truncate" title={`${tracking.location.latitude.toFixed(6)}, ${tracking.location.longitude.toFixed(6)}`}>
                            {tracking.location.latitude.toFixed(6)},{" "}
                            {tracking.location.longitude.toFixed(6)}
                          </p>
                        </div>
                      </div>
                      <div className="h-8 border-l-2 border-dashed border-border ml-2.5" />
                    </>
                  )}
                <div className="flex items-start gap-3 opacity-90">
                  <MapPin
                    aria-hidden="true"
                    className="h-5 w-5 text-success flex-shrink-0 mt-0.5"
                  />
                  <div>
                    <p className="text-xs font-bold uppercase tracking-wider text-foreground">
                      Pickup Point
                    </p>
                    <p
                      className="text-xs text-foreground max-w-[190px] truncate"
                      title={order.pickup_address}
                    >
                      {order.pickup_address}
                    </p>
                  </div>
                </div>
                <div className="h-8 border-l-2 border-dashed border-border ml-2.5 opacity-90" />
                <div className="flex items-start gap-3 opacity-90">
                  <MapPin
                    aria-hidden="true"
                    className="h-5 w-5 text-error flex-shrink-0 mt-0.5"
                  />
                  <div>
                    <p className="text-xs font-bold uppercase tracking-wider text-foreground">
                      Destination Point
                    </p>
                    <p
                      className="text-xs text-foreground max-w-[190px] truncate"
                      title={order.dropoff_address}
                    >
                      {order.dropoff_address}
                    </p>
                  </div>
                </div>
              </div>
              {tracking?.location &&
                order.status.toLowerCase() !== "cancelled" && (
                  <a
                    href={`https://www.google.com/maps?q=${tracking.location.latitude},${tracking.location.longitude}`}
                    target="_blank"
                    rel="noreferrer"
                    className="inline-flex items-center gap-2 rounded-xl bg-primary px-4 py-2 text-xs font-bold text-primary-foreground transition hover:bg-primary/90"
                  >
                    <MapPin aria-hidden="true" className="h-4 w-4" /> Buka
                    posisi kurir
                  </a>
                )}
            </div>

            {/* Premium Courier Info Overlay Card */}
            <div className="p-4 bg-background/90 backdrop-blur-md border-t border-border flex items-center justify-between gap-4">
              {order.status.toLowerCase() === "cancelled" ? (
                <div className="flex items-center gap-3 text-error">
                  <AlertTriangle className="h-5 w-5" aria-hidden="true" />
                  <p className="text-sm font-medium">
                    Pesanan telah dibatalkan.
                  </p>
                </div>
              ) : order.courier_name ? (
                <>
                  <div className="flex items-center gap-3">
                    <div className="h-11 w-11 rounded-full bg-primary/20 border border-primary/20 flex items-center justify-center font-bold text-primary select-none text-base">
                      {order.courier_name
                        .split(" ")
                        .map((n: any) => n[0])
                        .join("")}
                    </div>
                    <div>
                      <p className="text-xs text-muted-foreground leading-tight">
                        Kurir Terpilih
                      </p>
                      <p className="text-sm font-bold text-foreground">
                        {order.courier_name}
                      </p>
                      <p className="text-xs text-muted-foreground">
                        ⭐ {order.courier_rating || "5.0"} |{" "}
                        {order.courier_vehicle || "Motor"} (
                        {order.courier_plate || "-"})
                      </p>
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={() =>
                      chatScrollRef.current?.scrollIntoView({
                        behavior: "smooth",
                        block: "center",
                      })
                    }
                    className="p-3 bg-primary/10 hover:bg-primary/20 text-primary border border-primary/20 rounded-xl transition duration-200 select-none shadow-sm"
                    aria-label="Buka obrolan dalam aplikasi"
                    title="Buka obrolan dalam aplikasi"
                  >
                    <Phone className="h-4 w-4" aria-hidden="true" />
                  </button>
                </>
              ) : (
                <div
                  className="space-y-2"
                  aria-busy="true"
                  aria-label="Mencari kurir"
                >
                  <Skeleton className="h-4 w-48 bg-surface-subtle" />
                  <Skeleton className="h-2 w-full bg-surface-subtle" />
                </div>
              )}
            </div>
          </div>

          <RouteSnapshotPanel order={order} tracking={tracking} />

          {/* Inline Chat Module */}
          <div className="bg-card/40 backdrop-blur-md border border-border rounded-2xl shadow-sm p-4 space-y-4">
            <div className="flex items-center gap-2 border-b border-border pb-3">
              <MessageSquare
                className="h-5 w-5 text-primary"
                aria-hidden="true"
              />
              <h2 className="text-sm font-bold">Obrolan dengan Kurir</h2>
            </div>
            <div
              ref={chatScrollRef}
              className="h-[210px] bg-background/40 border border-border rounded-xl p-3.5 overflow-y-auto space-y-3.5 scroll-smooth"
            >
              {chatsLoading && chatMessages.length === 0 ? (
                <div
                  className="space-y-2"
                  aria-busy="true"
                  aria-label="Memuat chat"
                >
                  <Skeleton className="h-8 w-4/5 bg-surface-subtle" />
                  <Skeleton className="ml-auto h-8 w-3/5 bg-surface-subtle" />
                  <Skeleton className="h-8 w-2/3 bg-surface-subtle" />
                </div>
              ) : chatMessages.length === 0 ? (
                <div className="h-full flex flex-col items-center justify-center text-center space-y-2 opacity-30">
                  <MessageSquare className="h-8 w-8" aria-hidden="true" />
                  <p className="text-xs font-medium uppercase tracking-wide">
                    Belum ada percakapan
                  </p>
                </div>
              ) : (
                chatMessages.map((msg: any) => {
                  const isMe = msg.sender_role === "customer";
                  const isImage = msg.message_type === "image";
                  return (
                    <div
                      key={msg.id}
                      className={`flex flex-col max-w-[80%] space-y-1 ${
                        isMe ? "ml-auto items-end" : "items-start"
                      }`}
                    >
                      <div
                        className={cn(
                          "px-3.5 py-2.5 rounded-2xl text-xs font-normal leading-relaxed overflow-hidden",
                          isMe
                            ? "bg-primary text-primary-foreground rounded-tr-none shadow-md shadow-primary/20"
                            : "bg-surface-subtle border border-border text-foreground rounded-tl-none",
                          isImage && "p-1",
                        )}
                      >
                        {isImage ? (
                          <button
                            type="button"
                            className="inline-flex max-w-full rounded-xl focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
                            aria-label="Buka lampiran gambar chat kurir"
                            title="Buka lampiran gambar chat kurir"
                            onClick={() =>
                              window.open(
                                `${api.defaults.baseURL}${msg.message}`,
                                "_blank",
                                "noopener,noreferrer",
                              )
                            }
                          >
                            <img
                              src={`${api.defaults.baseURL}${msg.message}`}
                              alt="Lampiran gambar chat kurir"
                              loading="lazy"
                              decoding="async"
                              className="max-w-full rounded-xl transition-opacity hover:opacity-90"
                            />
                          </button>
                        ) : (
                          msg.message
                        )}
                      </div>
                      <span className="text-xs text-muted-foreground px-1 select-none">
                        {formatTime(msg.created_at)}
                      </span>
                    </div>
                  );
                })
              )}
            </div>

            <AnimatePresence>
              {previewImage && (
                <motion.div
                  initial={{ opacity: 0, height: 0 }}
                  animate={{ opacity: 1, height: "auto" }}
                  exit={{ opacity: 0, height: 0 }}
                  className="p-3 bg-muted/20 border border-border rounded-xl flex items-center gap-3 mb-2"
                >
                  <div className="relative group">
                    <img
                      src={previewImage}
                      alt="Preview"
                      className="h-14 w-14 object-cover rounded-lg border border-border"
                    />
                    <button
                      type="button"
                      onClick={() => {
                        setPreviewImage(null);
                        setSelectedFile(null);
                      }}
                      aria-label="Hapus gambar terpilih" title="Hapus gambar terpilih"
                      className="absolute -top-2 -right-2 p-1 bg-error text-on-error rounded-full shadow-lg"
                    >
                      <X size={10} aria-hidden="true" />
                    </button>
                  </div>
                  <div className="flex-1">
                    <p className="text-xs font-bold text-primary">
                      Gambar siap kirim
                    </p>
                    <p className="text-xs text-muted-foreground">
                      Klik kirim untuk mengunggah
                    </p>
                  </div>
                </motion.div>
              )}
            </AnimatePresence>

            <form onSubmit={handleSendMessage} className="flex gap-2">
              <input
                type="file"
                aria-label="Lampirkan gambar"
                ref={fileInputRef}
                className="hidden"
                accept="image/*"
                onChange={(e) => {
                  const file = e.target.files?.[0];
                  if (file) {
                    setSelectedFile(file);
                    setPreviewImage(URL.createObjectURL(file));
                  }
                }}
              />
              <button
                type="button"
                disabled={!order.courier_name}
                onClick={() => fileInputRef.current?.click()}
                aria-label="Lampirkan gambar"
                title="Lampirkan gambar"
                className="p-3 rounded-xl bg-surface-subtle border border-border text-muted-foreground hover:text-foreground transition-all disabled:cursor-not-allowed disabled:opacity-60"
              >
                <ImageIcon size={18} aria-hidden="true" />
              </button>
              <input
                type="text"
                aria-label="Pesan dukungan order"
                value={chatInput}
                onChange={(e) => setChatInput(e.target.value)}
                onPaste={handlePaste}
                disabled={!order.courier_name}
                placeholder={
                  previewImage
                    ? "Tambah keterangan..."
                    : order.courier_name
                      ? "Ketik pesan atau paste gambar..."
                      : "Menunggu kurir ditugaskan..."
                }
                className="flex-1 bg-background/50 border border-border rounded-xl px-4 py-2.5 text-sm focus:outline-none focus:ring-2 focus:ring-primary/40 focus:border-primary/40 transition duration-200 disabled:cursor-not-allowed disabled:opacity-60"
              />
              <button
                type="submit"
                disabled={
                  (!chatInput.trim() && !previewImage) ||
                  !order.courier_name ||
                  uploading
                }
                aria-label={uploading ? "Mengunggah pesan" : "Kirim pesan"}
                title={uploading ? "Mengunggah pesan" : "Kirim pesan"}
                className="p-3 bg-primary hover:bg-primary/90 text-primary-foreground rounded-xl transition duration-200 shadow-sm disabled:cursor-not-allowed disabled:opacity-60 disabled:grayscale"
              >
                {uploading ? (
                  <Loader2
                    className="animate-spin h-4 w-4"
                    aria-hidden="true"
                  />
                ) : (
                  <Send className="h-4 w-4" aria-hidden="true" />
                )}
              </button>
            </form>
          </div>
        </div>

        {/* Right Details Column */}
        <div className="col-span-1 lg:col-span-7 space-y-6">
          {/* Order Data Summary */}
          <div className="p-6 bg-card/40 backdrop-blur-md border border-border rounded-2xl shadow-sm space-y-6">
            <div className="border-b border-border pb-4">
              <h2 className="text-lg font-bold text-foreground tracking-tight flex items-center gap-2">
                <Calendar className="h-5 w-5 text-primary" aria-hidden="true" />{" "}
                Rincian Order & Pengiriman
              </h2>
            </div>
            <div className="grid grid-cols-1 md:grid-cols-2 gap-x-6 gap-y-4">
              <div className="space-y-1">
                <p className="text-xs font-bold text-muted-foreground tracking-wider uppercase">
                  Nama Penerima
                </p>
                <p className="text-sm font-semibold">
                  {order.recipient_name || "-"}
                </p>
              </div>
              <div className="space-y-1">
                <p className="text-xs font-bold text-muted-foreground tracking-wider uppercase">
                  Nomor Telepon Penerima
                </p>
                <p className="text-sm">{order.recipient_phone_masked || "-"}</p>
              </div>
              <div className="space-y-1">
                <p className="text-xs font-bold text-muted-foreground tracking-wider uppercase">
                  Metode Pengiriman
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
              <div className="space-y-1">
                <p className="text-xs font-bold text-muted-foreground tracking-wider uppercase">
                  Jarak Tempuh
                </p>
                <p className="text-sm">
                  {order.distance_km ? `${order.distance_km} km` : "-"}
                </p>
              </div>
              <div className="space-y-1 md:col-span-2">
                <p className="text-xs font-bold text-muted-foreground tracking-wider uppercase">
                  Alamat Dropoff
                </p>
                <p className="text-sm text-foreground-secondary leading-normal">
                  {order.dropoff_address || "-"}
                </p>
              </div>
              <div className="space-y-1 md:col-span-2">
                <p className="text-xs font-bold text-muted-foreground tracking-wider uppercase">
                  Catatan Order
                </p>
                <p className="text-sm text-foreground-secondary italic leading-relaxed">
                  {order.customer_notes || "Tidak ada catatan khusus."}
                </p>
              </div>
            </div>
          </div>

          <OrderPriceBreakdown
            totalPriceIdr={order.total_price_idr}
            paymentStatus={order.payment_status}
            deliveryStatus={order.status}
          />

          {hasPackageDetails && (
            <div className="p-6 bg-card/40 backdrop-blur-md border border-border rounded-2xl shadow-sm space-y-5">
              <div className="flex items-center justify-between gap-3 border-b border-border pb-3">
                <h2 className="text-base font-bold text-foreground tracking-tight flex items-center gap-2">
                  <Package
                    className="h-5 w-5 text-primary"
                    aria-hidden="true"
                  />{" "}
                  Rincian paket
                </h2>
                {packageCount > 0 && (
                  <span className="rounded-full border border-border bg-surface-subtle px-3 py-1 text-xs font-semibold text-muted-foreground">
                    {packageCount} paket
                  </span>
                )}
              </div>
              <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                <div className="rounded-xl border border-border bg-background/40 p-4">
                  <p className="text-xs font-bold uppercase tracking-wider text-muted-foreground">
                    Kategori
                  </p>
                  <p className="mt-1 text-sm font-semibold text-foreground">
                    {packageDetails.category || packageDetails.size_tier || "-"}
                  </p>
                </div>
                <div className="rounded-xl border border-border bg-background/40 p-4">
                  <p className="text-xs font-bold uppercase tracking-wider text-muted-foreground">
                    Berat
                  </p>
                  <p className="mt-1 text-sm font-semibold text-foreground">
                    {packageWeight > 0 ? `${packageWeight} kg` : "-"}
                  </p>
                </div>
                <div className="rounded-xl border border-border bg-background/40 p-4 md:col-span-2">
                  <p className="text-xs font-bold uppercase tracking-wider text-muted-foreground">
                    Isi paket
                  </p>
                  <p className="mt-1 text-sm leading-6 text-foreground-secondary">
                    {packageDetails.item_description ||
                      packageDetails.description ||
                      "-"}
                  </p>
                </div>
                <div className="rounded-xl border border-border bg-background/40 p-4">
                  <p className="text-xs font-bold uppercase tracking-wider text-muted-foreground">
                    Dimensi
                  </p>
                  <p className="mt-1 text-sm font-semibold text-foreground">
                    {packageLength > 0 || packageWidth > 0 || packageHeight > 0
                      ? `${packageLength || "-"} × ${packageWidth || "-"} × ${packageHeight || "-"} cm`
                      : "-"}
                  </p>
                </div>
                <div className="rounded-xl border border-border bg-background/40 p-4">
                  <p className="text-xs font-bold uppercase tracking-wider text-muted-foreground">
                    Validasi dimensi
                  </p>
                  <p className="mt-1 text-sm font-semibold text-foreground">
                    {packageDetails.dimensions_scanned
                      ? "Scan selesai"
                      : "Manual / tidak wajib scan"}
                  </p>
                </div>
              </div>
            </div>
          )}

          {/* Order Pricing Breakdown Card */}
          <div className="p-6 bg-card/40 backdrop-blur-md border border-border rounded-2xl shadow-sm space-y-4">
            <h2 className="text-base font-bold text-foreground tracking-tight flex items-center gap-2 border-b border-border pb-3">
              Kalkulasi Biaya
            </h2>
            <div className="space-y-2.5 text-sm">
              <div className="flex justify-between">
                <span className="text-muted-foreground">Ongkos dasar</span>
                <span className="font-medium">
                  {formatPrice(order.base_price_idr || 0)}
                </span>
              </div>
              <div className="flex justify-between">
                <span className="text-muted-foreground">
                  Surge & Volumetrik Surcharge
                </span>
                <span className="font-medium">
                  {formatPrice(order.volumetric_surcharge_idr || 0)}
                </span>
              </div>
              <div className="flex justify-between">
                <span className="text-muted-foreground">Asuransi barang</span>
                <span className="font-medium">
                  {formatPrice(order.insurance_premium_idr || 0)}
                </span>
              </div>
              <div className="pt-2 border-t border-border flex justify-between font-bold text-base bg-surface-subtle p-3 rounded-xl">
                <span>TOTAL HARGA</span>
                <span className="text-primary">
                  {formatPrice(order.total_price_idr || 0)}
                </span>
              </div>
            </div>
          </div>

          {foodItems.length > 0 && (
            <div className="p-6 bg-card/40 backdrop-blur-md border border-border rounded-2xl shadow-sm space-y-5">
              <div className="flex items-center justify-between gap-3 border-b border-border pb-3">
                <h2 className="text-base font-bold text-foreground tracking-tight flex items-center gap-2">
                  <UtensilsCrossed
                    className="h-5 w-5 text-primary"
                    aria-hidden="true"
                  />{" "}
                  Rincian pesanan food
                </h2>
                <div className="flex items-center gap-2">
                  <span className="rounded-full border border-border bg-surface-subtle px-3 py-1 text-xs font-semibold text-muted-foreground">
                    {foodItems.length} item
                  </span>
                </div>
              </div>
              <div className="space-y-3">
                {foodItems.map((item: any, index: any) => {
                  const itemName =
                    item.name || item.item_name || "Item makanan";
                  const quantity = Number(item.quantity || 1);
                  const subtotal = Number(item.subtotal || 0);
                  const variants = Array.isArray(item.variants)
                    ? item.variants
                    : [];
                  return (
                    <div
                      key={`${itemName}-${index}`}
                      className="flex items-start justify-between gap-4 rounded-xl border border-border bg-background/40 p-4"
                    >
                      <div className="min-w-0 flex-1">
                        <p className="text-sm font-bold text-foreground">
                          {quantity}× {itemName}
                        </p>
                        {variants.length > 0 && (
                          <p className="mt-1 text-xs leading-5 text-muted-foreground">
                            {variants
                              .map((variant: any) => {
                                const variantName = String(
                                  variant.variant_name || "",
                                ).trim();
                                const optionName = String(
                                  variant.option_name || "",
                                ).trim();
                                return variantName
                                  ? `${variantName}: ${optionName}`
                                  : optionName;
                              })
                              .filter(Boolean)
                              .join(" · ")}
                          </p>
                        )}
                        {item.notes && (
                          <p className="mt-1 text-xs leading-5 text-muted-foreground">
                            Catatan: {item.notes}
                          </p>
                        )}
                      </div>
                      {subtotal > 0 && (
                        <p className="shrink-0 text-sm font-bold text-primary">
                          {formatPrice(subtotal)}
                        </p>
                      )}
                    </div>
                  );
                })}
              </div>
            </div>
          )}

          {/* Timeline Tracking Flow */}
          <div className="p-6 bg-card/40 backdrop-blur-md border border-border rounded-2xl shadow-sm space-y-6">
            <h2 className="text-base font-bold text-foreground tracking-tight flex items-center gap-2 border-b border-border pb-3">
              <Sparkles className="h-5 w-5 text-primary" aria-hidden="true" />{" "}
              Timeline Tracking
            </h2>
            <div className="relative pl-6 space-y-6 border-l-2 border-border ml-3">
              {events.length === 0 ? (
                <div className="flex items-start gap-4">
                  <div className="absolute left-[-9px] h-4 w-4 bg-primary rounded-full border-2 border-background flex items-center justify-center animate-ping" />
                  <div>
                    <h3 className="text-xs font-bold uppercase tracking-wider text-muted-foreground">
                      Order Diterima
                    </h3>
                    <p className="text-sm text-foreground font-medium">
                      Sistem sedang memproses booking Anda.
                    </p>
                  </div>
                </div>
              ) : (
                events.map((event: any, i: any) => (
                  <div key={event.id} className="relative">
                    <div
                      className={`absolute left-[-15px] top-1.5 h-4 w-4 rounded-full border-2 border-background flex items-center justify-center ${
                        i === events.length - 1
                          ? "bg-primary text-primary animate-pulse"
                          : "bg-success text-on-success"
                      }`}
                    />
                    <div className="space-y-1">
                      <div className="flex items-center justify-between">
                        <h3 className="text-sm font-bold tracking-tight text-foreground capitalize">
                          {event.event_type?.replace(/_/g, " ")}
                        </h3>
                        <span className="text-xs text-muted-foreground font-medium">
                          {formatDate(event.created_at)}
                        </span>
                      </div>
                      <p className="text-sm text-muted-foreground leading-normal">
                        {event.description}
                      </p>
                    </div>
                  </div>
                ))
              )}
            </div>
          </div>

          {carrierEvents.length > 0 && (
            <div className="p-6 bg-card/40 backdrop-blur-md border border-border rounded-2xl shadow-sm space-y-6">
              <div className="flex items-center justify-between gap-3 border-b border-border pb-3">
                <h2 className="text-base font-bold text-foreground tracking-tight flex items-center gap-2">
                  <Truck className="h-5 w-5 text-primary" aria-hidden="true" />{" "}
                  Update Kurir Eksternal
                </h2>
                <span className="rounded-full border border-border bg-surface-subtle px-3 py-1 text-xs font-semibold text-muted-foreground">
                  {carrierEvents.length} update
                </span>
              </div>
              <div className="space-y-3">
                {carrierEvents.map((event: any) => {
                  const statusPresentation = presentCarrierStatus(
                    event.canonical_status,
                  );
                  const providerStatus = String(
                    event.provider_status || "",
                  ).trim();
                  return (
                    <div
                      key={event.id}
                      className={cn(
                        "rounded-xl border bg-background/40 p-4",
                        statusPresentation.isUnknown
                          ? "border-warning"
                          : "border-border",
                      )}
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex items-center gap-2">
                          <CarrierStatusBadge status={event.canonical_status} />
                          <span className="text-xs font-semibold text-muted-foreground">
                            {event.provider}
                          </span>
                        </div>
                        <span className="text-xs text-muted-foreground">
                          {formatDate(event.occurred_at || event.received_at)}
                        </span>
                      </div>
                      {statusPresentation.isUnknown && (
                        <p className="mt-2 text-sm text-warning">
                          {statusPresentation.description}
                        </p>
                      )}
                      {providerStatus &&
                        providerStatus.toUpperCase() !==
                          statusPresentation.label && (
                          <p className="mt-2 text-sm text-foreground-secondary">
                            Status {event.provider}: {providerStatus}
                          </p>
                        )}
                      {event.provider_status_description && (
                        <p className="mt-1 text-sm text-muted-foreground">
                          {event.provider_status_description}
                        </p>
                      )}
                      <div className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
                        {event.provider_status_code && (
                          <span>Kode: {event.provider_status_code}</span>
                        )}
                        {event.provider_location && (
                          <span>Lokasi: {event.provider_location}</span>
                        )}
                      </div>
                    </div>
                  );
                })}
              </div>
            </div>
          )}

          <div className="p-6 bg-card/40 backdrop-blur-md border border-border rounded-2xl shadow-sm space-y-5">
            <div className="flex items-center justify-between gap-3 border-b border-border pb-3">
              <h2 className="text-base font-bold text-foreground tracking-tight flex items-center gap-2">
                <ImageIcon
                  className="h-5 w-5 text-primary"
                  aria-hidden="true"
                />{" "}
                Bukti pickup, POD, dan pembatalan
              </h2>
              <span className="rounded-full border border-border bg-surface-subtle px-3 py-1 text-xs font-semibold text-muted-foreground">
                {proofs.length} bukti
              </span>
            </div>

            {proofs.length === 0 ? (
              <div className="rounded-xl border border-border bg-background/40 p-4 text-sm text-muted-foreground">
                Bukti operasional akan muncul setelah kurir melakukan scan
                pickup, foto barang, POD, atau pembatalan sebelum pickup.
              </div>
            ) : (
              <div className="space-y-4">
                {proofGroups.cancellation.map((proof: any) => (
                  <div
                    key={proof.id}
                    className="rounded-xl border border-error bg-error-surface p-4"
                  >
                    <div className="flex items-start gap-3">
                      <AlertTriangle
                        className="mt-0.5 h-5 w-5 text-error"
                        aria-hidden="true"
                      />
                      <div className="flex-1">
                        <p className="text-sm font-bold text-error">
                          {proof.proof_label || "Bukti pembatalan pickup"}
                        </p>
                        <p className="mt-1 text-xs leading-5 text-error">
                          {proof.reason_note ||
                            proof.override_reason?.replace(/^[^:]+:\s*/, "") ||
                            "Kurir mengirim alasan pembatalan sebelum barang dipickup."}
                        </p>
                        <p className="mt-2 text-xs font-medium text-error">
                          {formatTrackingTime(proof.recorded_at || undefined)}
                        </p>
                      </div>
                    </div>
                    {proof.photo_url && (
                      <button
                        type="button"
                        onClick={() =>
                          setActivePhoto(uploadUrl(proof.photo_url))
                        }
                        className="mt-3 overflow-hidden rounded-xl border border-error"
                      >
                        <img
                          src={uploadUrl(proof.photo_url)}
                          srcSet={uploadSrcSet(uploadUrl(proof.photo_url))}
                          sizes="(max-width: 768px) 100vw, 640px"
                          alt={proof.proof_label || "Bukti pembatalan"}
                          loading="lazy"
                          decoding="async"
                          className="h-40 w-full object-cover transition hover:opacity-90"
                        />
                      </button>
                    )}
                  </div>
                ))}

                {(["pickup", "pod"] as const).map((group: any) => {
                  const groupProofs = proofGroups[group];
                  if (groupProofs.length === 0) return null;
                  return (
                    <div
                      key={group}
                      className="rounded-xl border border-border bg-background/40 p-4"
                    >
                      <div className="mb-3 flex items-center gap-2">
                        <CheckCircle2
                          className="h-5 w-5 text-primary"
                          aria-hidden="true"
                        />
                        <p className="text-sm font-bold text-foreground">
                          {group === "pickup" ? "Bukti pickup" : "Bukti POD"}
                        </p>
                      </div>
                      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                        {groupProofs.map((proof: any) => {
                          const imageUrl = uploadUrl(
                            proof.photo_url || proof.image_urls?.[0],
                          );
                          return (
                            <div
                              key={proof.id}
                              className="rounded-xl border border-border bg-surface-subtle p-3"
                            >
                              <p className="text-sm font-semibold text-foreground">
                                {proof.proof_label ||
                                  proof.scan_type ||
                                  "Bukti pengiriman"}
                              </p>
                              <p className="mt-1 text-xs font-medium text-muted-foreground">
                                {formatTrackingTime(
                                  proof.recorded_at || undefined,
                                )}
                              </p>
                              {imageUrl ? (
                                <button
                                  type="button"
                                  onClick={() => setActivePhoto(imageUrl)}
                                  className="mt-3 block overflow-hidden rounded-lg border border-border"
                                >
                                  <img
                                    src={imageUrl}
                                    srcSet={uploadSrcSet(imageUrl)}
                                    sizes="(max-width: 640px) 100vw, 320px"
                                    alt={
                                      proof.proof_label || "Bukti pengiriman"
                                    }
                                    loading="lazy"
                                    decoding="async"
                                    className="h-36 w-full object-cover transition hover:opacity-90"
                                  />
                                </button>
                              ) : (
                                <div className="mt-3 rounded-lg border border-border bg-surface-subtle px-3 py-2 text-xs text-muted-foreground">
                                  Scan tercatat tanpa foto.
                                </div>
                              )}
                            </div>
                          );
                        })}
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          {(serviceProofs.length > 0 || serviceReportNotes) && (
            <div className="p-6 bg-card/40 backdrop-blur-md border border-border rounded-2xl shadow-sm space-y-5">
              <div className="flex items-center justify-between gap-3 border-b border-border pb-3">
                <h2 className="text-base font-bold text-foreground tracking-tight flex items-center gap-2">
                  <ImageIcon className="h-5 w-5 text-primary" aria-hidden="true" /> Bukti layanan
                </h2>
                <span className="rounded-full border border-border bg-surface-subtle px-3 py-1 text-xs font-semibold text-muted-foreground">
                  {serviceProofs.length} bukti
                </span>
              </div>

              {serviceProofs.length > 0 && (
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  {serviceProofs.map((proof: any) => {
                    const imageUrl = uploadUrl(proof.url);
                    return (
                      <div
                        key={proof.label}
                        className="rounded-xl border border-border bg-surface-subtle p-3"
                      >
                        <div className="mb-2 flex items-center justify-between gap-3">
                          <p className="text-sm font-semibold text-foreground">
                            {proof.label}
                          </p>
                          {proof.signature ? (
                            <FileSignature
                              className="h-4 w-4 text-primary"
                              aria-hidden="true"
                            />
                          ) : (
                            <ImageIcon
                              className="h-4 w-4 text-muted-foreground"
                              aria-hidden="true"
                            />
                          )}
                        </div>
                        <button
                          type="button"
                          onClick={() => setActivePhoto(imageUrl)}
                          className="block overflow-hidden rounded-lg border border-border"
                        >
                          <img
                            src={imageUrl}
                            srcSet={uploadSrcSet(imageUrl)}
                            sizes="(max-width: 640px) 100vw, 320px"
                            alt={proof.label}
                            loading="lazy"
                            decoding="async"
                            className="h-36 w-full object-cover transition hover:opacity-90"
                          />
                        </button>
                      </div>
                    );
                  })}
                </div>
              )}

              {serviceReportNotes && (
                <div className="rounded-xl border border-border bg-background/40 p-4">
                  <p className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
                    Catatan kurir
                  </p>
                  <p className="mt-2 whitespace-pre-line text-sm leading-6 text-foreground-secondary">
                    {serviceReportNotes}
                  </p>
                </div>
              )}
            </div>
          )}
        </div>
      </div>

      <AnimatePresence>
        {activePhoto && (
          <motion.button
            type="button"
            className="fixed inset-0 z-50 flex items-center justify-center bg-scrim/80 p-6 backdrop-blur-sm"
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            onClick={() => setActivePhoto(null)}
          >
            <img
              src={activePhoto}
              alt="Bukti pengiriman"
              className="max-h-[86vh] max-w-[92vw] rounded-2xl border border-border object-contain shadow-2xl"
            />
          </motion.button>
        )}
      </AnimatePresence>

      <DisputeModal
        isOpen={isDisputeModalOpen}
        onClose={() => setIsDisputeModalOpen(false)}
        orderId={id as string}
        isOnDemand={order.service_category === "on_demand"}
        onSuccess={() => {
          addNotification({
            title: "Terkirim",
            message: "Laporan Anda telah kami terima dan akan segera diproses.",
            type: "success",
          });
        }}
      />

      {/* Cancel Confirmation Modal */}
      <AnimatePresence>
        {showCancelModal && (
          <div className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-scrim/60 backdrop-blur-sm animate-in fade-in">
            <FocusTrap active>
              <motion.div
                initial={{ scale: 0.95, opacity: 0 }}
                animate={{ scale: 1, opacity: 1 }}
                exit={{ scale: 0.95, opacity: 0 }}
                role="dialog"
                aria-modal="true"
                aria-labelledby="cancel-order-dialog-title"
                aria-describedby="cancel-order-dialog-description"
                className="relative w-full max-w-md overflow-hidden rounded-2xl border border-border bg-card p-6 shadow-2xl backdrop-blur-xl"
              >
                <div className="flex items-center justify-between border-b border-border pb-4">
                  <div className="flex items-center gap-3">
                    <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-error-surface border border-error text-error">
                      <AlertTriangle className="h-5 w-5" aria-hidden="true" />
                    </div>
                    <div>
                      <h3
                        id="cancel-order-dialog-title"
                        className="text-lg font-bold text-foreground"
                      >
                        Konfirmasi Pembatalan
                      </h3>
                      <p
                        id="cancel-order-dialog-description"
                        className="text-xs text-muted-foreground"
                      >
                        Pengembalian dana 100% otomatis
                      </p>
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={() => setShowCancelModal(false)}
                    disabled={cancellingOrder}
                    aria-label="Tutup konfirmasi pembatalan" title="Tutup konfirmasi pembatalan"
                    className="rounded-lg p-1 text-muted-foreground hover:bg-surface-subtle hover:text-foreground transition"
                  >
                    <X className="h-5 w-5" aria-hidden="true" />
                  </button>
                </div>

                <div className="my-5 space-y-3 text-sm text-muted-foreground">
                  <p>
                    Apakah Anda yakin ingin membatalkan pesanan{" "}
                    <strong className="text-foreground">
                      {order.order_number}
                    </strong>
                    ?
                  </p>
                  <div className="rounded-xl border border-border bg-surface/[0.02] p-3.5 space-y-2">
                    <div className="flex items-center gap-2 text-success text-xs font-semibold">
                      <CheckCircle2
                        className="h-4 w-4 shrink-0"
                        aria-hidden="true"
                      />
                      Dana akan dikembalikan penuh (100%)
                    </div>
                    <p className="text-xs leading-relaxed text-foreground-muted">
                      Proses refund ke metode pembayaran awal atau saldo dompet
                      Anda akan diproses secara instan oleh sistem.
                    </p>
                  </div>
                </div>

                <div className="flex items-center justify-end gap-3 pt-2 border-t border-border">
                  <button
                    type="button"
                    onClick={() => setShowCancelModal(false)}
                    disabled={cancellingOrder}
                    className="px-4 py-2 rounded-xl border border-border bg-surface-subtle text-sm font-medium text-foreground hover:bg-surface-subtle transition disabled:opacity-60"
                  >
                    Batal
                  </button>
                  <button
                    type="button"
                    onClick={handleCancelOrder}
                    disabled={cancellingOrder}
                    className="px-4 py-2 rounded-xl bg-error hover:bg-error text-sm font-semibold text-on-error transition flex items-center gap-2 shadow-lg shadow-error disabled:opacity-60"
                  >
                    {cancellingOrder ? (
                      <Loader2
                        className="h-4 w-4 animate-spin"
                        aria-hidden="true"
                      />
                    ) : null}
                    Ya, Batalkan Pesanan
                  </button>
                </div>
              </motion.div>
            </FocusTrap>
          </div>
        )}
      </AnimatePresence>
    </div>
  );
}
