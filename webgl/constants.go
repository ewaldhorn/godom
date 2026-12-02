package webgl

// Standard WebGL2 enumeration constants.
const (
	// Clear buffer bit masks.
	DEPTH_BUFFER_BIT   uint32 = 0x00000100
	STENCIL_BUFFER_BIT uint32 = 0x00000400
	COLOR_BUFFER_BIT   uint32 = 0x00004000

	// Primitive topologies.
	POINTS         uint32 = 0x0000
	LINES          uint32 = 0x0001
	LINE_LOOP      uint32 = 0x0002
	LINE_STRIP     uint32 = 0x0003
	TRIANGLES      uint32 = 0x0004
	TRIANGLE_STRIP uint32 = 0x0005
	TRIANGLE_FAN   uint32 = 0x0006

	// Buffer targets and usage hints.
	ARRAY_BUFFER         uint32 = 0x8892
	ELEMENT_ARRAY_BUFFER uint32 = 0x8893
	UNIFORM_BUFFER       uint32 = 0x8A11
	COPY_READ_BUFFER     uint32 = 0x8F36
	COPY_WRITE_BUFFER    uint32 = 0x8F37
	STREAM_DRAW          uint32 = 0x88E0
	STATIC_DRAW          uint32 = 0x88E4
	DYNAMIC_DRAW         uint32 = 0x88E8

	// Data types.
	BYTE           uint32 = 0x1400
	UNSIGNED_BYTE  uint32 = 0x1401
	SHORT          uint32 = 0x1402
	UNSIGNED_SHORT uint32 = 0x1403
	INT            uint32 = 0x1404
	UNSIGNED_INT   uint32 = 0x1405
	FLOAT          uint32 = 0x1406

	// Enable / disable capabilities.
	BLEND               uint32 = 0x0BE2
	CULL_FACE           uint32 = 0x0B44
	DEPTH_TEST          uint32 = 0x0B71
	SCISSOR_TEST        uint32 = 0x0C11
	STENCIL_TEST        uint32 = 0x0B90
	DITHER              uint32 = 0x0BD0
	POLYGON_OFFSET_FILL uint32 = 0x8037

	// Blending factors and equations.
	ZERO                  uint32 = 0
	ONE                   uint32 = 1
	SRC_COLOR             uint32 = 0x0300
	ONE_MINUS_SRC_COLOR   uint32 = 0x0301
	SRC_ALPHA             uint32 = 0x0302
	ONE_MINUS_SRC_ALPHA   uint32 = 0x0303
	DST_ALPHA             uint32 = 0x0304
	ONE_MINUS_DST_ALPHA   uint32 = 0x0305
	DST_COLOR             uint32 = 0x0306
	ONE_MINUS_DST_COLOR   uint32 = 0x0307
	FUNC_ADD              uint32 = 0x8006
	FUNC_SUBTRACT         uint32 = 0x800A
	FUNC_REVERSE_SUBTRACT uint32 = 0x800B
	MIN                   uint32 = 0x8007
	MAX                   uint32 = 0x8008

	// Depth comparisons and face culling.
	NEVER          uint32 = 0x0200
	LESS           uint32 = 0x0201
	EQUAL          uint32 = 0x0202
	LEQUAL         uint32 = 0x0203
	GREATER        uint32 = 0x0204
	NOTEQUAL       uint32 = 0x0205
	GEQUAL         uint32 = 0x0206
	ALWAYS         uint32 = 0x0207
	FRONT          uint32 = 0x0404
	BACK           uint32 = 0x0405
	FRONT_AND_BACK uint32 = 0x0408
	CW             uint32 = 0x0900
	CCW            uint32 = 0x0901

	// Textures and pixel unpack settings.
	TEXTURE_2D                     uint32 = 0x0DE1
	TEXTURE_CUBE_MAP               uint32 = 0x8513
	TEXTURE_2D_ARRAY               uint32 = 0x8C1A
	TEXTURE_BINDING_2D             uint32 = 0x8069
	TEXTURE0                       uint32 = 0x84C0
	TEXTURE_MAG_FILTER             uint32 = 0x2800
	TEXTURE_MIN_FILTER             uint32 = 0x2801
	TEXTURE_WRAP_S                 uint32 = 0x2802
	TEXTURE_WRAP_T                 uint32 = 0x2803
	NEAREST                        uint32 = 0x2600
	LINEAR                         uint32 = 0x2601
	NEAREST_MIPMAP_NEAREST         uint32 = 0x2700
	LINEAR_MIPMAP_NEAREST          uint32 = 0x2701
	NEAREST_MIPMAP_LINEAR          uint32 = 0x2702
	LINEAR_MIPMAP_LINEAR           uint32 = 0x2703
	REPEAT                         uint32 = 0x2901
	CLAMP_TO_EDGE                  uint32 = 0x812F
	MIRRORED_REPEAT                uint32 = 0x8370
	ALPHA                          uint32 = 0x1906
	RGB                            uint32 = 0x1907
	RGBA                           uint32 = 0x1908
	RED                            uint32 = 0x1903
	RG                             uint32 = 0x8227
	R8                             uint32 = 0x8229
	RG8                            uint32 = 0x822B
	RGB8                           uint32 = 0x8051
	RGBA8                          uint32 = 0x8058
	SRGB8_ALPHA8                   uint32 = 0x8C43
	RGBA16F                        uint32 = 0x881A
	RGBA32F                        uint32 = 0x8814
	HALF_FLOAT                     uint32 = 0x140B
	UNSIGNED_INT_24_8              uint32 = 0x84FA
	DEPTH_COMPONENT16              uint32 = 0x81A5
	DEPTH_COMPONENT24              uint32 = 0x81A6
	DEPTH24_STENCIL8               uint32 = 0x88F0
	UNPACK_ALIGNMENT               uint32 = 0x0CF5
	UNPACK_FLIP_Y_WEBGL            uint32 = 0x9240
	UNPACK_PREMULTIPLY_ALPHA_WEBGL uint32 = 0x9241
	INVALID_INDEX                  uint32 = 0xFFFFFFFF

	// Framebuffers, renderbuffers, shaders, and error codes.
	FRAMEBUFFER                   uint32 = 0x8D40
	READ_FRAMEBUFFER              uint32 = 0x8CA8
	DRAW_FRAMEBUFFER              uint32 = 0x8CA9
	RENDERBUFFER                  uint32 = 0x8D41
	COLOR_ATTACHMENT0             uint32 = 0x8CE0
	DEPTH_ATTACHMENT              uint32 = 0x8D00
	STENCIL_ATTACHMENT            uint32 = 0x8D20
	DEPTH_STENCIL_ATTACHMENT      uint32 = 0x821A
	FRAMEBUFFER_COMPLETE          uint32 = 0x8CD5
	FRAGMENT_SHADER               uint32 = 0x8B30
	VERTEX_SHADER                 uint32 = 0x8B31
	COMPILE_STATUS                uint32 = 0x8B81
	LINK_STATUS                   uint32 = 0x8B82
	NO_ERROR                      uint32 = 0
	INVALID_ENUM                  uint32 = 0x0500
	INVALID_VALUE                 uint32 = 0x0501
	INVALID_OPERATION             uint32 = 0x0502
	OUT_OF_MEMORY                 uint32 = 0x0505
	INVALID_FRAMEBUFFER_OPERATION uint32 = 0x0506
)
