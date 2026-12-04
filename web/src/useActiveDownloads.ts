import { useMemo } from "react";
import { useLiveResource } from "./useLiveResource";
import { type DownloadJob, type DownloadPage } from "./api";

/**
 * Polls the active download queue so lists and detail pages can show
 * queued/downloading/importing progress without each caller re-implementing
 * the lookup. Only the first page (24 active jobs) is considered; that covers
 * the realistic concurrent queue.
 */
export function useActiveDownloads() {
  const downloads = useLiveResource<DownloadPage>("/downloads?page=1", 5000);
  return useMemo(() => {
    const byMovie = new Map<number, DownloadJob>();
    const byEpisode = new Map<number, DownloadJob>();
    for (const job of downloads.data?.items ?? []) {
      if (job.state === "completed" || job.state === "cancelled") continue;
      if (!byMovie.has(job.movie_id)) byMovie.set(job.movie_id, job);
      for (const target of job.targets ?? []) {
        if (!byEpisode.has(target.episode_id))
          byEpisode.set(target.episode_id, job);
      }
    }
    return { byMovie, byEpisode, loading: downloads.loading };
  }, [downloads.data, downloads.loading]);
}
