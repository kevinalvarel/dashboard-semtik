import { useState, useMemo } from "react";
import { toast } from "sonner";
import { useAttendance } from "@/hooks/use-attendance";
import type { AttendanceParticipant } from "@/api/attendance";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Search,
  Copy,
  Check,
  ArrowUpRight,
  Users,
  X,
  RefreshCw,
  ChevronLeft,
  ChevronRight,
  AlertCircle,
} from "lucide-react";

interface ParticipantLookupTableProps {
  onUseCode: (qrCode: string, participantName: string) => void;
}

type StatusQuickFilter = "semua" | "belum_hadir";

const PAGE_SIZE = 10;

export function ParticipantLookupTable({
  onUseCode,
}: ParticipantLookupTableProps) {
  const [searchQuery, setSearchQuery] = useState("");
  const [statusFilter, setStatusFilter] =
    useState<StatusQuickFilter>("semua");
  const [currentPage, setCurrentPage] = useState(1);
  const [copiedId, setCopiedId] = useState<string | number | null>(null);

  const {
    data: apiResponse,
    isLoading,
    isFetching,
    isError,
    refetch,
  } = useAttendance();

  const participants: AttendanceParticipant[] = useMemo(() => {
    const rawList = apiResponse?.data || apiResponse?.participants || [];
    if (!Array.isArray(rawList)) return [];

    return rawList.map((item: any) => {
      const isMahasiswa = Boolean(
        item.kategori === "mahasiswa" ||
          item.nim ||
          item.fakultas ||
          item.prodi,
      );
      const kategori: "mahasiswa" | "umkm" =
        item.kategori ?? (isMahasiswa ? "mahasiswa" : "umkm");

      const status =
        item.attendance?.status ?? (item.isCheckedIn ? "hadir" : "belum hadir");

      return {
        id: item.id ?? Math.random().toString(),
        kategori,
        nim: item.nim ? String(item.nim) : "",
        nama: item.nama || "Tanpa Nama",
        email: item.email || "",
        prodi: item.prodi || "",
        universitas: item.universitas || "",
        bidang: item.bidang || "",
        qrCode: item.qrCode || item.qr_code || "",
        isCheckedIn: status === "hadir",
      };
    });
  }, [apiResponse]);

  const belumHadirCount = useMemo(
    () => participants.filter((p) => !p.isCheckedIn).length,
    [participants],
  );

  const filteredParticipants = useMemo(() => {
    const query = searchQuery.trim().toLowerCase();

    return participants.filter((p) => {
      if (statusFilter === "belum_hadir" && p.isCheckedIn) {
        return false;
      }

      if (!query) return true;

      return (
        p.nama.toLowerCase().includes(query) ||
        (p.qrCode && p.qrCode.toLowerCase().includes(query)) ||
        (p.nim && String(p.nim).toLowerCase().includes(query)) ||
        (p.email && p.email.toLowerCase().includes(query))
      );
    });
  }, [participants, searchQuery, statusFilter]);

  const totalPages = Math.max(
    1,
    Math.ceil(filteredParticipants.length / PAGE_SIZE),
  );
  const validPage = Math.min(currentPage, totalPages);

  const paginatedParticipants = useMemo(() => {
    const start = (validPage - 1) * PAGE_SIZE;
    return filteredParticipants.slice(start, start + PAGE_SIZE);
  }, [filteredParticipants, validPage]);

  const handleCopyCode = async (participant: AttendanceParticipant) => {
    if (!participant.qrCode) {
      toast.error("Kode QR tidak tersedia untuk peserta ini");
      return;
    }

    try {
      await navigator.clipboard.writeText(participant.qrCode);
      setCopiedId(participant.id);
      toast.success("ID QR berhasil disalin", {
        description: `${participant.nama} (${participant.qrCode})`,
      });
      setTimeout(() => {
        setCopiedId((prev) => (prev === participant.id ? null : prev));
      }, 1800);
    } catch {
      toast.error("Gagal menyalin ke clipboard");
    }
  };

  const handleSearchChange = (value: string) => {
    setSearchQuery(value);
    setCurrentPage(1);
  };

  const handleStatusChange = (value: StatusQuickFilter) => {
    setStatusFilter(value);
    setCurrentPage(1);
  };

  return (
    <Card>
      <CardHeader className="pb-4">
        <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
          <div className="space-y-1">
            <CardTitle className="text-base flex items-center gap-2">
              <Users className="h-4 w-4 text-primary" />
              Cari Peserta (Helper Input Manual)
            </CardTitle>
            <CardDescription>
              Cari nama peserta yang belum mendapatkan QR, lalu klik ID QR untuk
              salin otomatis (1 klik) atau gunakan langsung ke Input Manual.
            </CardDescription>
          </div>
          <div className="flex items-center gap-2 shrink-0">
            <Badge variant="outline" className="font-normal">
              {filteredParticipants.length} / {participants.length} peserta
            </Badge>
            <Button
              type="button"
              variant="outline"
              size="icon"
              className="h-8 w-8"
              onClick={() => refetch()}
              disabled={isFetching}
              title="Muat ulang data peserta"
            >
              <RefreshCw
                className={`h-3.5 w-3.5 ${isFetching ? "animate-spin" : ""}`}
              />
            </Button>
          </div>
        </div>

        {/* Search & Quick Filter Bar */}
        <div className="flex flex-col sm:flex-row gap-3 pt-3">
          <div className="relative flex-1">
            <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground pointer-events-none" />
            <Input
              placeholder="Cari nama peserta, NIM, email, atau ID QR..."
              value={searchQuery}
              onChange={(e) => handleSearchChange(e.target.value)}
              className="pl-9 pr-9"
            />
            {searchQuery && (
              <button
                type="button"
                onClick={() => handleSearchChange("")}
                className="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground transition-colors"
                aria-label="Hapus pencarian"
              >
                <X className="h-4 w-4" />
              </button>
            )}
          </div>

          <div className="inline-flex rounded-md border bg-muted/40 p-1 shrink-0 self-start sm:self-auto">
            <Button
              type="button"
              size="sm"
              variant={statusFilter === "semua" ? "default" : "ghost"}
              className="h-7 px-3 text-xs"
              onClick={() => handleStatusChange("semua")}
            >
              Semua ({participants.length})
            </Button>
            <Button
              type="button"
              size="sm"
              variant={statusFilter === "belum_hadir" ? "default" : "ghost"}
              className="h-7 px-3 text-xs"
              onClick={() => handleStatusChange("belum_hadir")}
            >
              Belum Hadir ({belumHadirCount})
            </Button>
          </div>
        </div>
      </CardHeader>

      <CardContent className="p-0">
        {isError ? (
          <div className="p-8 text-center text-muted-foreground flex flex-col items-center gap-3">
            <AlertCircle className="h-8 w-8 text-destructive/80" />
            <p className="text-sm">Gagal memuat daftar peserta.</p>
            <Button variant="outline" size="sm" onClick={() => refetch()}>
              Coba Lagi
            </Button>
          </div>
        ) : (
          <>
            <div className="overflow-x-auto border-t">
              <Table>
                <TableHeader>
                  <TableRow className="bg-muted/30 hover:bg-muted/30">
                    <TableHead className="w-[40%] pl-6">Nama Peserta</TableHead>
                    <TableHead className="w-[35%]">
                      ID Pendaftaran / Kode QR (Klik untuk Salin)
                    </TableHead>
                    <TableHead className="w-[12%]">Status</TableHead>
                    <TableHead className="w-[13%] text-right pr-6">
                      Aksi
                    </TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {isLoading ? (
                    Array.from({ length: 5 }).map((_, idx) => (
                      <TableRow key={idx}>
                        <TableCell className="pl-6">
                          <Skeleton className="h-4 w-44 mb-1.5" />
                          <Skeleton className="h-3 w-32" />
                        </TableCell>
                        <TableCell>
                          <Skeleton className="h-7 w-52" />
                        </TableCell>
                        <TableCell>
                          <Skeleton className="h-5 w-20" />
                        </TableCell>
                        <TableCell className="text-right pr-6">
                          <Skeleton className="h-8 w-20 ml-auto" />
                        </TableCell>
                      </TableRow>
                    ))
                  ) : paginatedParticipants.length === 0 ? (
                    <TableRow>
                      <TableCell
                        colSpan={4}
                        className="h-28 text-center text-muted-foreground"
                      >
                        {searchQuery
                          ? `Tidak ada peserta yang cocok dengan "${searchQuery}".`
                          : "Tidak ada data peserta."}
                      </TableCell>
                    </TableRow>
                  ) : (
                    paginatedParticipants.map((participant) => {
                      const isCopied = copiedId === participant.id;
                      const secondaryInfo =
                        participant.kategori === "umkm"
                          ? [
                              "UMKM",
                              participant.bidang,
                              participant.email,
                            ]
                              .filter(Boolean)
                              .join(" • ")
                          : [
                              participant.nim ? `NIM ${participant.nim}` : "",
                              participant.email,
                            ]
                              .filter(Boolean)
                              .join(" • ");

                      return (
                        <TableRow key={participant.id}>
                          <TableCell className="pl-6">
                            <div className="font-medium text-foreground">
                              {participant.nama}
                            </div>
                            {secondaryInfo && (
                              <div className="text-xs text-muted-foreground truncate max-w-xs">
                                {secondaryInfo}
                              </div>
                            )}
                          </TableCell>

                          <TableCell>
                            {participant.qrCode ? (
                              <button
                                type="button"
                                onClick={() => handleCopyCode(participant)}
                                title="Klik untuk menyalin seluruh ID QR"
                                className="group inline-flex items-center gap-2 max-w-full rounded-md border bg-muted/40 hover:bg-muted px-2.5 py-1.5 text-left transition-colors cursor-pointer"
                              >
                                <span className="font-mono text-xs text-foreground break-all select-all">
                                  {participant.qrCode}
                                </span>
                                {isCopied ? (
                                  <Check className="h-3.5 w-3.5 text-emerald-500 shrink-0" />
                                ) : (
                                  <Copy className="h-3.5 w-3.5 text-muted-foreground group-hover:text-foreground shrink-0 transition-colors" />
                                )}
                              </button>
                            ) : (
                              <span className="text-xs text-muted-foreground">
                                Tidak ada QR
                              </span>
                            )}
                          </TableCell>

                          <TableCell>
                            {participant.isCheckedIn ? (
                              <Badge
                                variant="default"
                                className="bg-emerald-500/15 text-emerald-700 dark:text-emerald-400 border-emerald-500/30 hover:bg-emerald-500/20"
                              >
                                Hadir
                              </Badge>
                            ) : (
                              <Badge variant="outline">Belum Hadir</Badge>
                            )}
                          </TableCell>

                          <TableCell className="text-right pr-6">
                            <Button
                              type="button"
                              size="sm"
                              variant={
                                participant.isCheckedIn ? "outline" : "default"
                              }
                              disabled={!participant.qrCode}
                              onClick={() =>
                                onUseCode(participant.qrCode, participant.nama)
                              }
                              className="gap-1.5 h-8"
                            >
                              Gunakan
                              <ArrowUpRight className="h-3.5 w-3.5" />
                            </Button>
                          </TableCell>
                        </TableRow>
                      );
                    })
                  )}
                </TableBody>
              </Table>
            </div>

            {/* Pagination Footer */}
            {filteredParticipants.length > PAGE_SIZE && (
              <div className="flex items-center justify-between px-6 py-3 border-t text-xs text-muted-foreground">
                <span>
                  Menampilkan {(validPage - 1) * PAGE_SIZE + 1}–
                  {Math.min(
                    validPage * PAGE_SIZE,
                    filteredParticipants.length,
                  )}{" "}
                  dari {filteredParticipants.length} peserta
                </span>
                <div className="flex items-center gap-1.5">
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    className="h-7 px-2"
                    disabled={validPage <= 1}
                    onClick={() => setCurrentPage((p) => Math.max(1, p - 1))}
                  >
                    <ChevronLeft className="h-3.5 w-3.5" />
                  </Button>
                  <span className="px-2 font-medium text-foreground">
                    {validPage} / {totalPages}
                  </span>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    className="h-7 px-2"
                    disabled={validPage >= totalPages}
                    onClick={() =>
                      setCurrentPage((p) => Math.min(totalPages, p + 1))
                    }
                  >
                    <ChevronRight className="h-3.5 w-3.5" />
                  </Button>
                </div>
              </div>
            )}
          </>
        )}
      </CardContent>
    </Card>
  );
}

