package spa

// The C structures a pw_stream exchanges with its user, as laid out on 64-bit Linux by PipeWire 0.3 and 1.x (spa/buffer/buffer.h, spa/utils/hook.h, pipewire/stream.h). abi_test.go pins their sizes and offsets to what the C compiler gives for those headers. Pointers are uintptr: the memory belongs to libpipewire and is read through unsafe.

// Buffer is struct spa_buffer.
type Buffer struct {
	NMetas, NDatas uint32
	Metas, Datas   uintptr
}

// Data is struct spa_data.
type Data struct {
	Type, Flags        uint32
	Fd                 int64
	MapOffset, MaxSize uint32
	Data, Chunk        uintptr
}

// Chunk is struct spa_chunk.
type Chunk struct {
	Offset, Size  uint32
	Stride, Flags int32
}

// Hook is struct spa_hook, which a listener registration fills in and the caller keeps alive; it is opaque here.
type Hook [6]uintptr

// PWBuffer is struct pw_buffer, what pw_stream_dequeue_buffer returns.
type PWBuffer struct {
	Buffer, UserData      uintptr
	Size, Requested, Time uint64
}

// StreamEventsVersion is PW_VERSION_STREAM_EVENTS of the StreamEvents layout below.
const StreamEventsVersion = 2

// StreamEvents is struct pw_stream_events: a version and C function pointers, zero where unused.
type StreamEvents struct {
	Version      uint32
	Destroy      uintptr
	StateChanged uintptr
	ControlInfo  uintptr
	IOChanged    uintptr
	ParamChanged uintptr
	AddBuffer    uintptr
	RemoveBuffer uintptr
	Process      uintptr
	Drained      uintptr
	Command      uintptr
	TriggerDone  uintptr
}
