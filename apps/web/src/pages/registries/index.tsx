import { useMutation, useQuery } from "@tanstack/react-query";
import { ArrowLeftIcon, LoaderIcon, PlusIcon, Trash2Icon } from "lucide-react";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import {
  Dialog,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Field, FieldError, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import {
  List,
  ListAction,
  ListContent,
  ListDescription,
  ListEmpty,
  ListIcon,
  ListItem,
  ListTitle,
} from "@/components/ui/list";
import { Skeleton } from "@/components/ui/skeleton";
import * as api from "@/lib/api";
import { type RegistryPreset, registryPresets } from "@/lib/registry-presets";

export default function GlobalRegistries() {
  const { data: registryList, isLoading } = useQuery(api.registries.list());
  const [dialogOpen, setDialogOpen] = useState(false);

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-semibold">Registries</h1>
          <p className="text-sm text-muted-foreground mt-1">
            Image pull secrets stored in the operator namespace.
          </p>
        </div>
        <Button
          size="sm"
          onPress={() => setDialogOpen(true)}
          isDisabled={isLoading}
          data-testid="registry-add-button"
        >
          <PlusIcon />
          Add registry
        </Button>
      </div>

      {isLoading ? (
        <div className="space-y-px">
          {Array.from({ length: 3 }).map((_, i) => (
            <Skeleton key={i} className="h-[62px] w-full rounded-none" />
          ))}
        </div>
      ) : !registryList || registryList.length === 0 ? (
        <ListEmpty>
          No registries configured. Add one to pull private container images.
        </ListEmpty>
      ) : (
        <List>
          {registryList.map((reg) => (
            <RegistryRow key={reg.name} registry={reg} />
          ))}
        </List>
      )}

      <AddRegistryDialog open={dialogOpen} onOpenChange={setDialogOpen} />
    </div>
  );
}

function RegistryRow({ registry }: { registry: api.Registry }) {
  const preset = registryPresets.find((p) => p.id === registry.name);
  const Icon = preset?.icon;
  const deleteRegistry = useMutation(api.registries.remove);

  return (
    <ListItem data-testid="registry-row" data-name={registry.name}>
      {Icon && (
        <ListIcon>
          <Icon />
        </ListIcon>
      )}
      <ListContent>
        <ListTitle>{preset?.name ?? registry.name}</ListTitle>
        <ListDescription className="font-mono">
          {registry.server}
          {registry.username ? ` · ${registry.username}` : ""}
        </ListDescription>
      </ListContent>
      <ListAction className="sm:opacity-0 sm:group-hover/list-item:opacity-100 sm:group-focus-within/list-item:opacity-100 transition-opacity">
        <Button
          size="icon-sm"
          variant="ghost"
          aria-label={`Delete ${preset?.name ?? registry.name}`}
          className="text-muted-foreground hover:text-destructive"
          isDisabled={deleteRegistry.isPending}
          onPress={() =>
            deleteRegistry.mutate(registry.name, {
              onSuccess: () =>
                toast.success(`Removed ${preset?.name ?? registry.name}`),
              onError: (err: Error) => toast.error(err.message),
            })
          }
          data-testid="registry-row-delete"
        >
          {deleteRegistry.isPending ? (
            <LoaderIcon className="size-3.5 animate-spin" />
          ) : (
            <Trash2Icon className="size-3.5" />
          )}
        </Button>
      </ListAction>
    </ListItem>
  );
}

function AddRegistryDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const [step, setStep] = useState<string>("picker");
  const preset =
    step !== "picker" ? registryPresets.find((p) => p.id === step) : undefined;

  const handleOpenChange = (v: boolean) => {
    if (v) setStep("picker");
    onOpenChange(v);
  };

  return (
    <Dialog
      isOpen={open}
      onOpenChange={handleOpenChange}
      className="p-0 gap-0 overflow-hidden"
    >
      {preset ? (
        <RegistryForm
          preset={preset}
          onBack={() => setStep("picker")}
          onSuccess={() => onOpenChange(false)}
        />
      ) : (
        <RegistryPicker onSelect={setStep} />
      )}
    </Dialog>
  );
}

function RegistryPicker({ onSelect }: { onSelect: (id: string) => void }) {
  return (
    <Command className="rounded-none border-0">
      <CommandInput placeholder="Search registries..." />
      <CommandList
        renderEmptyState={() => <CommandEmpty>No registry found.</CommandEmpty>}
      >
        <CommandGroup heading="Registries">
          {registryPresets.map((preset) => {
            const Icon = preset.icon;
            return (
              <CommandItem
                key={preset.id}
                textValue={preset.name}
                onAction={() => onSelect(preset.id)}
                data-testid={`registry-preset-${preset.id}`}
              >
                <Icon className="text-muted-foreground" />
                {preset.name}
              </CommandItem>
            );
          })}
        </CommandGroup>
      </CommandList>
    </Command>
  );
}

interface RegistryFormValues {
  customName: string;
  customServer: string;
  username: string;
  password: string;
}

function RegistryForm({
  preset,
  onBack,
  onSuccess,
}: {
  preset: RegistryPreset;
  onBack: () => void;
  onSuccess: () => void;
}) {
  const isCustom = preset.id === "custom";
  const {
    register,
    handleSubmit,
    formState: { errors, isSubmitted },
  } = useForm<RegistryFormValues>({
    defaultValues: {
      customName: "",
      customServer: "",
      username: "",
      password: "",
    },
    mode: "onSubmit",
    reValidateMode: "onChange",
  });
  const showError = (field: keyof RegistryFormValues): boolean =>
    isSubmitted && !!errors[field];
  const createRegistry = useMutation(api.registries.create);

  const onSubmit = handleSubmit((data) => {
    createRegistry.mutate(
      {
        name: isCustom ? data.customName.trim().toLowerCase() : preset.id,
        server: isCustom ? data.customServer.trim() : preset.url,
        username: data.username.trim(),
        password: data.password,
      },
      {
        onSuccess: () => {
          toast.success("Registry added");
          onSuccess();
        },
        onError: (err: Error) => toast.error(err.message),
      },
    );
  });

  return (
    <form onSubmit={onSubmit} className="flex flex-col">
      <DialogHeader className="px-6 pt-4 pb-0 flex-row items-center gap-3 space-y-0">
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label="Back to registry list"
          onPress={onBack}
        >
          <ArrowLeftIcon className="size-4" />
        </Button>
        <DialogTitle>{preset.name}</DialogTitle>
      </DialogHeader>

      <div className="space-y-3 px-6 py-4">
        {isCustom && (
          <>
            <Field data-invalid={showError("customName") && !!errors.customName}>
              <FieldLabel htmlFor="registry-name">Secret name</FieldLabel>
              <Input
                id="registry-name"
                {...register("customName", {
                  required: "Name is required",
                })}
                placeholder="my-registry"
                autoFocus
                data-testid="registry-form-name"
                aria-invalid={showError("customName") && !!errors.customName}
              />
              {showError("customName") && (
                <FieldError errors={[errors.customName]} />
              )}
            </Field>
            <Field
              data-invalid={showError("customServer") && !!errors.customServer}
            >
              <FieldLabel htmlFor="registry-url">Registry host</FieldLabel>
              <Input
                id="registry-url"
                {...register("customServer", {
                  required: "Registry host is required",
                })}
                placeholder="registry.example.com"
                className="font-mono"
                data-testid="registry-form-url"
                aria-invalid={
                  showError("customServer") && !!errors.customServer
                }
              />
              {showError("customServer") && (
                <FieldError errors={[errors.customServer]} />
              )}
            </Field>
          </>
        )}
        <Field data-invalid={showError("username") && !!errors.username}>
          <FieldLabel htmlFor="registry-username">Username</FieldLabel>
          <Input
            id="registry-username"
            {...register("username", { required: "Username is required" })}
            placeholder="username"
            autoFocus={!isCustom}
            data-testid="registry-form-username"
            aria-invalid={showError("username") && !!errors.username}
          />
          {showError("username") && <FieldError errors={[errors.username]} />}
        </Field>
        <Field data-invalid={showError("password") && !!errors.password}>
          <FieldLabel htmlFor="registry-password">Password / Token</FieldLabel>
          <Input
            id="registry-password"
            {...register("password", {
              required: "Password or token is required",
            })}
            type="password"
            placeholder="••••••••"
            data-testid="registry-form-password"
            aria-invalid={showError("password") && !!errors.password}
          />
          {showError("password") && <FieldError errors={[errors.password]} />}
        </Field>
      </div>

      <DialogFooter className="px-6 py-4 border-t mx-0 mb-0 rounded-none">
        <Button
          type="submit"
          className="w-full"
          isDisabled={createRegistry.isPending}
          data-testid="registry-form-submit"
        >
          {createRegistry.isPending ? "Adding..." : "Add registry"}
        </Button>
      </DialogFooter>
    </form>
  );
}
