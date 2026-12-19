import { Avatar, AvatarFallback } from '@omni/ui/components/avatar';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@omni/ui/components/dropdown-menu';
import { SidebarError, SidebarMenu, SidebarMenuButton, SidebarMenuItem } from '@omni/ui/components/sidebar';
import { Link } from '@tanstack/react-router';
import { ChevronsUpDownIcon, LogOutIcon, UserIcon } from 'lucide-react';
import type { ReactNode } from 'react';

export interface Choice<T extends string> {
  label: string;
  value: T;
  options: { value: T; label: string }[];
  onChange: (value: T) => void;
  disabled?: boolean;
}

export interface UserMenuProps<L extends string, T extends string> {
  name: string;
  email: string;
  language: Choice<L>;
  theme: Choice<T>;
  /** More preferences of this device, like what to open after resolving a conversation. */
  more?: Choice<string>[];
  /**
   * The availability for automatic assignment (spec 0027), first in the menu, with its dot on the
   * avatar: green, amber or grey.
   */
  availability?: Choice<string> & { dot: ReactNode; statusLabel: string };
  profileLabel: string;
  logoutLabel: string;
  logoutPending: boolean;
  onLogout: () => void;
  /** What could not be done (save the language, log out), shown under the button. */
  error?: string;
  /** Entries the app adds before the profile, like "Install Omni" (spec 0030 §9.1). */
  extra?: ReactNode;
}

function Choices<T extends string>({ label, value, options, onChange, disabled }: Choice<T>) {
  return (
    <>
      <DropdownMenuSeparator />
      <DropdownMenuLabel>{label}</DropdownMenuLabel>
      <DropdownMenuRadioGroup value={value} onValueChange={(next) => onChange(next as T)} aria-label={label}>
        {options.map((option) => (
          <DropdownMenuRadioItem key={option.value} value={option.value} disabled={disabled}>
            {option.label}
          </DropdownMenuRadioItem>
        ))}
      </DropdownMenuRadioGroup>
    </>
  );
}

/** Who is signed in, their preferences, the profile and the way out (spec 0006 §9). */
export function UserMenu<L extends string, T extends string>(props: UserMenuProps<L, T>) {
  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <SidebarMenuButton size="lg" tooltip={props.name}>
              <span className="relative">
                <Avatar aria-hidden="true">
                  <AvatarFallback>{props.name.slice(0, 1).toUpperCase()}</AvatarFallback>
                </Avatar>
                {props.availability ? (
                  <span className="absolute -right-0.5 -bottom-0.5 flex rounded-full bg-sidebar p-0.5">
                    {props.availability.dot}
                  </span>
                ) : null}
              </span>
              <span className="min-w-0 flex-1 truncate">
                {props.name}
                {props.availability ? <span className="sr-only">, {props.availability.statusLabel}</span> : null}
              </span>
              <ChevronsUpDownIcon aria-hidden="true" />
            </SidebarMenuButton>
          </DropdownMenuTrigger>
          <DropdownMenuContent side="top" align="start" className="min-w-56">
            <DropdownMenuLabel>
              <span className="block truncate">{props.name}</span>
              <span className="block truncate font-normal text-muted-foreground">{props.email}</span>
            </DropdownMenuLabel>
            {props.availability ? <Choices {...props.availability} /> : null}
            <Choices {...props.language} />
            <Choices {...props.theme} />
            {props.more?.map((choice) => (
              <Choices key={choice.label} {...choice} />
            ))}
            {props.extra}
            <DropdownMenuSeparator />
            <DropdownMenuItem asChild>
              <Link to="/settings/profile">
                <UserIcon aria-hidden="true" />
                {props.profileLabel}
              </Link>
            </DropdownMenuItem>
            <DropdownMenuItem disabled={props.logoutPending} onSelect={props.onLogout}>
              <LogOutIcon aria-hidden="true" />
              {props.logoutLabel}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
        {props.error ? (
          <SidebarError className="group-data-[collapsible=icon]:bottom-2">{props.error}</SidebarError>
        ) : null}
      </SidebarMenuItem>
    </SidebarMenu>
  );
}
