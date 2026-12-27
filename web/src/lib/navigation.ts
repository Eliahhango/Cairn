import {
  Bug,
  ClipboardList,
  FolderKanban,
  FolderOpen,
  LayoutDashboard,
  ScrollText,
  Brain,
  type LucideIcon,
} from "lucide-react";

export interface NavItem {
  id: string;
  title: string;
  url: string;
  icon: LucideIcon;
}

export interface NavGroup {
  id: number;
  label: string;
  items: NavItem[];
}

export const sidebarItems: NavGroup[] = [
  {
    id: 1,
    label: "Development",
    items: [
      { id: "dashboard", title: "Dashboard", url: "/dashboard", icon: LayoutDashboard },
      { id: "projects", title: "Projects", url: "/projects", icon: FolderKanban },
      { id: "findings", title: "Findings", url: "/findings", icon: Bug },
      { id: "approvals", title: "Approvals", url: "/approvals", icon: ClipboardList },
      { id: "workspace", title: "Workspace", url: "/workspace", icon: FolderOpen },
    ],
  },
  {
    id: 2,
    label: "System",
    items: [
      { id: "provider", title: "Provider", url: "/provider", icon: Brain },
      { id: "audit-log", title: "Audit log", url: "/audit-log", icon: ScrollText },
    ],
  },
];
