import { useToast } from '~/composables/useToast'

/** Downloads a report as CSV. The request carries the sign-in token, which a plain link cannot. */
export function useReportExport() {
  const api = useApi()
  const toast = useToast()

  return async (type: string) => {
    // On success $fetch hands back the file itself; on failure useApi returns its error envelope.
    const res: unknown = await api.get(`/reports/export?type=${type}&format=csv`, { responseType: 'blob' })
    if (!(res instanceof Blob)) {
      toast.warning('The export could not be downloaded.')
      return
    }
    const url = URL.createObjectURL(res)
    const link = document.createElement('a')
    link.href = url
    link.download = `report-${type}.csv`
    link.click()
    URL.revokeObjectURL(url)
  }
}
