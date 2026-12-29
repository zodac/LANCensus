// The device list's search and filters in the address, so that a view of it can be bookmarked or shared.
import type { Filters, Menu, Tab } from "./devices"

export interface ListView {
    filters: Filters
    query: string
}

const menus: Menu[] = ["deviceType", "owner", "room", "target"]
const tabs: Tab[] = ["online", "offline", "new"]

// "/" if nothing is searched or filtered.
export function listAddress({ filters, query }: ListView): string {
    const found = new URLSearchParams()
    if (filters.tab !== "all") {
        found.set("show", filters.tab)
    }
    if (query.trim() !== "") {
        found.set("search", query.trim())
    }
    for (const menu of menus) {
        for (const value of filters[menu]) {
            found.append(menu, value)
        }
    }
    const text = found.toString()
    return text === "" ? "/" : `/?${text}`
}

// What such an address shows. What a menu doesn't offer filters nothing (usableFilters in devices.ts), so an old link still works.
export function readAddress(search: string): ListView {
    const found = new URLSearchParams(search)
    const values = (menu: Menu): string[] => [...new Set(found.getAll(menu))].filter(value => value !== "")
    return {
        filters: {
            tab: tabs.find(tab => tab === found.get("show")) ?? "all",
            deviceType: values("deviceType"), owner: values("owner"), room: values("room"), target: values("target"),
        },
        query: found.get("search") ?? "",
    }
}
