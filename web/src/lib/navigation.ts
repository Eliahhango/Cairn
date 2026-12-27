import {
  Bot,
  Brain,
  Bug,
  ClipboardList,
  Code2,
  FolderKanban,
  FolderOpen,
  Globe,
  LayoutDashboard,
  ListTodo,
  Plug,
  ScrollText,
  Settings2,
  Sparkles,
  Wrench,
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
    label: "Operations",
    items: [
      { id: "dashboard", title: "Dashboard", url: "/dashboard", icon: LayoutDashboard },
      { id: "tasks", title: "Tasks", url: "/tasks", icon: ListTodo },
      { id: "projects", title: "Projects", url: "/projects", icon: FolderKanban },
      { id: "website", title: "Website maker", url: "/website", icon: Globe },
      { id: "coding", title: "Coding", url: "/coding", icon: Code2 },
      { id: "findings", title: "Findings", url: "/findings", icon: Bug },
      { id: "approvals", title: "Approvals", url: "/approvals", icon: ClipboardList },
      { id: "workspace", title: "Workspace", url: "/workspace", icon: FolderOpen },
    ],
  },
  {
    id: 2,
    label: "System",
    items: [
      { id: "llm", title: "LLM", url: "/llm", icon: Brain },
      { id: "agents", title: "Agents", url: "/agents", icon: Bot },
      { id: "mcp", title: "MCP", url: "/mcp", icon: Plug },
      { id: "skills", title: "Skills", url: "/skills", icon: Sparkles },
      { id: "tools", title: "Tools", url: "/tools", icon: Wrench },
      { id: "logs", title: "Logs", url: "/logs", icon: ScrollText },
      { id: "settings", title: "System settings", url: "/settings", icon: Settings2 },
      { id: "audit-log", title: "Audit log", url: "/audit-log", icon: ScrollText },
    ],
  },
];
