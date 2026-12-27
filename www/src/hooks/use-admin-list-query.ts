import { useSearchParams } from "react-router"

function readPage(value: string | null): number {
  if (!value || !/^\d+$/.test(value)) return 1
  const page = Number(value)
  return page >= 1 && page <= 2147483647 ? page : 1
}

// 管理后台列表查询参数：page/pageSize/keyword 与筛选字段都放在 URL。
export function useAdminListQuery(defaultPageSize = 20) {
  const [params, setParams] = useSearchParams()
  const page = readPage(params.get("page"))
  const rawPageSize = Number(params.get("pageSize"))
  const pageSize =
    [8, 10, 20, 50, 100].includes(rawPageSize) && rawPageSize > 0
      ? rawPageSize
      : defaultPageSize
  const keyword = params.get("keyword") ?? ""
  const get = (key: string) => params.get(key) ?? ""

  function update(
    patch: Record<string, string | number | undefined>,
    options: { resetPage?: boolean; replace?: boolean } = {}
  ) {
    const { resetPage = true, replace = true } = options
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        for (const [key, value] of Object.entries(patch)) {
          if (value === "" || value === undefined) next.delete(key)
          else next.set(key, String(value))
        }
        if (resetPage && !("page" in patch)) next.delete("page")
        return next
      },
      { replace }
    )
  }

  return {
    params,
    page,
    pageSize,
    keyword,
    get,
    update,
    setKeyword: (value: string) => update({ keyword: value }),
    setFilter: (key: string, value: string) =>
      update({ [key]: value }),
    setPage: (value: number) =>
      update(
        { page: value > 1 ? value : "" },
        { resetPage: false, replace: false }
      ),
  }
}
