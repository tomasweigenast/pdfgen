//go:build cgo && pdfgen_hb_alloc

#include <atomic>
#include <cstddef>
#include <cstdint>
#include <cstdlib>
#include <new>

namespace {

// The prefix keeps the returned pointer as aligned as a malloc result.
struct alignas(std::max_align_t) Allocation {
  size_t size;
};

std::atomic<uint64_t> live_bytes{0};

}

extern "C" uint64_t pdf_hb_live_bytes() {
  return live_bytes.load(std::memory_order_relaxed);
}

extern "C" void *hb_malloc_impl(size_t size) {
  if (size > SIZE_MAX - sizeof(Allocation))
    return nullptr;
  void *block = std::malloc(sizeof(Allocation) + size);
  if (!block)
    return nullptr;
  auto *header = new (block) Allocation{size};
  live_bytes.fetch_add(size, std::memory_order_relaxed);
  return header + 1;
}

extern "C" void *hb_calloc_impl(size_t count, size_t size) {
  if (size && count > (SIZE_MAX - sizeof(Allocation)) / size)
    return nullptr;
  const size_t bytes = count * size;
  void *block = std::calloc(1, sizeof(Allocation) + bytes);
  if (!block)
    return nullptr;
  auto *header = new (block) Allocation{bytes};
  live_bytes.fetch_add(bytes, std::memory_order_relaxed);
  return header + 1;
}

extern "C" void hb_free_impl(void *ptr) {
  if (!ptr)
    return;
  auto *header = static_cast<Allocation *>(ptr) - 1;
  live_bytes.fetch_sub(header->size, std::memory_order_relaxed);
  std::free(header);
}

extern "C" void *hb_realloc_impl(void *ptr, size_t size) {
  if (!ptr)
    return hb_malloc_impl(size);
  if (!size) {
    hb_free_impl(ptr);
    return nullptr;
  }
  if (size > SIZE_MAX - sizeof(Allocation))
    return nullptr;
  auto *header = static_cast<Allocation *>(ptr) - 1;
  const size_t old_size = header->size;
  void *block = std::realloc(header, sizeof(Allocation) + size);
  if (!block)
    return nullptr;
  header = new (block) Allocation{size};
  if (size >= old_size)
    live_bytes.fetch_add(size - old_size, std::memory_order_relaxed);
  else
    live_bytes.fetch_sub(old_size - size, std::memory_order_relaxed);
  return header + 1;
}
