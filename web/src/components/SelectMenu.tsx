import { useEffect, useId, useRef, useState } from 'react'
import type { KeyboardEvent } from 'react'
import { ArrowDownIcon } from './icons'

export interface SelectOption {
  value: string
  label: string
  hint?: string
}

interface Props {
  ariaLabel: string
  value: string
  options: SelectOption[]
  placeholder?: string
  disabled?: boolean
  onChange: (value: string) => void
}

export function SelectMenu({ ariaLabel, value, options, placeholder, disabled = false, onChange }: Props) {
  const [open, setOpen] = useState(false)
  const [activeIndex, setActiveIndex] = useState(-1)
  const rootRef = useRef<HTMLDivElement>(null)
  const triggerRef = useRef<HTMLButtonElement>(null)
  const listRef = useRef<HTMLDivElement>(null)
  const listId = useId()
  const selected = options.find((option) => option.value === value)

  useEffect(() => {
    if (!open) return
    function onPointerDown(event: MouseEvent) {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) {
        setOpen(false)
      }
    }
    document.addEventListener('mousedown', onPointerDown)
    return () => document.removeEventListener('mousedown', onPointerDown)
  }, [open])

  useEffect(() => {
    if (!open || activeIndex < 0) return
    const node = listRef.current?.querySelector<HTMLElement>(`[data-index="${activeIndex}"]`)
    node?.scrollIntoView({ block: 'nearest' })
  }, [open, activeIndex])

  function openList() {
    if (disabled) return
    const index = options.findIndex((option) => option.value === value)
    setActiveIndex(index >= 0 ? index : options.length > 0 ? 0 : -1)
    setOpen(true)
  }

  function closeList() {
    setOpen(false)
  }

  function choose(option: SelectOption) {
    onChange(option.value)
    setOpen(false)
    triggerRef.current?.focus()
  }

  function handleKeyDown(event: KeyboardEvent<HTMLButtonElement>) {
    if (disabled) return
    if (!open) {
      if (event.key === 'ArrowDown' || event.key === 'ArrowUp' || event.key === 'Enter' || event.key === ' ') {
        event.preventDefault()
        openList()
      }
      return
    }
    if (event.key === 'ArrowDown') {
      event.preventDefault()
      setActiveIndex((current) => Math.min(options.length - 1, current + 1))
      return
    }
    if (event.key === 'ArrowUp') {
      event.preventDefault()
      setActiveIndex((current) => Math.max(0, current - 1))
      return
    }
    if (event.key === 'Home') {
      event.preventDefault()
      setActiveIndex(0)
      return
    }
    if (event.key === 'End') {
      event.preventDefault()
      setActiveIndex(options.length - 1)
      return
    }
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault()
      if (activeIndex >= 0 && activeIndex < options.length) {
        choose(options[activeIndex])
      }
      return
    }
    if (event.key === 'Escape') {
      event.preventDefault()
      closeList()
      return
    }
    if (event.key === 'Tab') {
      closeList()
    }
  }

  return (
    <div ref={rootRef} className={`select-menu${open ? ' open' : ''}`}>
      <button
        ref={triggerRef}
        type="button"
        className="select-menu-trigger"
        role="combobox"
        aria-label={ariaLabel}
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={listId}
        aria-activedescendant={open && activeIndex >= 0 ? `${listId}-option-${activeIndex}` : undefined}
        disabled={disabled}
        onClick={() => (open ? closeList() : openList())}
        onKeyDown={handleKeyDown}
      >
        <span className={`select-menu-value${selected ? '' : ' placeholder'}`}>
          {selected?.label ?? placeholder ?? '请选择'}
        </span>
        <span className="select-menu-chevron" aria-hidden="true">
          <ArrowDownIcon size={14} />
        </span>
      </button>
      {open && (
        <div ref={listRef} id={listId} className="select-menu-list" role="listbox" aria-label={ariaLabel}>
          {options.length === 0 ? (
            <p className="select-menu-empty">暂无可选项</p>
          ) : (
            options.map((option, index) => {
              const isSelected = option.value === value
              const active = index === activeIndex
              return (
                <button
                  key={option.value}
                  id={`${listId}-option-${index}`}
                  data-index={index}
                  type="button"
                  className={`select-menu-option${isSelected ? ' selected' : ''}${active ? ' active' : ''}`}
                  role="option"
                  aria-selected={isSelected}
                  onMouseEnter={() => setActiveIndex(index)}
                  onClick={() => choose(option)}
                >
                  <span className="select-menu-check" aria-hidden="true">
                    {isSelected ? '✓' : ''}
                  </span>
                  <span className="select-menu-option-label">{option.label}</span>
                  {option.hint && <span className="select-menu-option-hint">{option.hint}</span>}
                </button>
              )
            })
          )}
        </div>
      )}
    </div>
  )
}
