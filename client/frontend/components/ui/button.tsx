import * as React from "react"
import { Slot } from "@radix-ui/react-slot"
import { cva, type VariantProps } from "class-variance-authority"
import { cn } from "@/lib/utils"

const buttonVariants = cva(
  "inline-flex items-center justify-center gap-2 rounded-md text-sm font-medium transition-colors focus-visible:ring-2 disabled:pointer-events-none disabled:opacity-50",
  { variants: {
      variant: { default:"bg-blue-600 text-white hover:bg-blue-700", outline:"border border-slate-300 hover:bg-slate-100" },
      size: { default:"h-9 px-4 py-2", icon:"size-9" }
    }, defaultVariants:{ variant:"default",size:"default" } }
)
type Props = React.ComponentProps<"button"> & VariantProps<typeof buttonVariants> & {asChild?:boolean}
export function Button({asChild=false,className,variant,size,...props}:Props){
  const Comp=asChild?Slot:"button"
  return <Comp className={cn(buttonVariants({variant,size}),className)} {...props}/>
}
