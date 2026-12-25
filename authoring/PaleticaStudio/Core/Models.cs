namespace PaleticaStudio.Core;

public readonly record struct Lab(double L, double A, double B);
public readonly record struct Vec(double X, double Y);
public sealed record CropBox(int X, int Y, int Side);
public sealed record ImagePixels(int Width, int Height, byte[] Bgra);
public sealed record Recipe(string Hex, string[] Pigments, int[] Portions, string Source, int Row)
{
    [JsonIgnore] public Lab Lab => ColourScience.ToLab(Hex);
    [JsonIgnore] public string Summary => string.Join(" · ", Pigments.Select((p,i) => PigmentNames.Get(p)+" "+Portions[i]));
    [JsonIgnore] public string Short => Hex+"  "+Summary;
}
public static class PigmentNames
{
    public static readonly Dictionary<string,string> All = new()
    {
        ["white"]="Белила",["lemon"]="Лимонная",["yellow"]="Жёлтая",["orange"]="Оранжевая",
        ["red"]="Красная",["magenta"]="Маджента",["violet"]="Фиолетовая",["ultramarine"]="Ультрамарин",
        ["phthalo_blue"]="Фтало синяя",["cerulean"]="Церулеум",["phthalo_green"]="Фтало зелёная",["black"]="Чёрная"
    };
    public static string Get(string id) => All.TryGetValue(id,out var name)?name:id;
}
public sealed class Swatch : INotifyPropertyChanged
{
    public string Id { get; set; } = "";
    public Recipe Recipe { get; set; } = null!;
    public Lab SourceLab { get; set; }
    public string DesiredHex { get; set; } = "";
    public bool Locked { get; set; }
    public int PixelCount { get; set; }
    [JsonIgnore] public string Hex => Recipe.Hex;
    [JsonIgnore] public string Summary => Recipe.Summary;
    [JsonIgnore] public double Error => ColourScience.DeltaE(SourceLab,Recipe.Lab);
    [JsonIgnore] public string Caption => $"{Id}   {Hex}";
    [JsonIgnore] public string Detail => $"{Recipe.Pigments.Length} краски · {Recipe.Portions.Sum()} порций · ΔE {Error:F1}";
    public event PropertyChangedEventHandler? PropertyChanged;
    public void Refresh() { foreach(var p in new[]{"Hex","Summary","Error","Caption","Detail","Locked","PixelCount"}) PropertyChanged?.Invoke(this,new PropertyChangedEventArgs(p)); }
    public Swatch Copy() => new(){Id=Id,Recipe=Recipe,SourceLab=SourceLab,DesiredHex=DesiredHex,Locked=Locked,PixelCount=PixelCount};
}
public sealed class EditorOptions
{
    public int Number { get; set; } = 7;
    public string Id { get; set; } = "level_007";
    public int ColourCount { get; set; } = 12;
    public int AnalysisSide { get; set; }
    public double MinArea { get; set; } = 160;
    public int SmoothIterations { get; set; } = 8;
    public double ContourTolerance { get; set; } = .35;
    public bool AutoDirection { get; set; } = true;
    public EditorOptions Copy() => (EditorOptions)MemberwiseClone();
}
public sealed class PatchOverride
{
    public string Id { get; set; } = Guid.NewGuid().ToString("N")[..10];
    public int[] Pixels { get; set; } = [];
    public double Angle { get; set; }
    public double Width { get; set; } = 12;
    public PatchOverride Copy()=>new(){Id=Id,Pixels=(int[])Pixels.Clone(),Angle=Angle,Width=Width};
}
public sealed class Patch
{
    public int Colour { get; set; }
    public int[] Pixels { get; set; } = [];
    public int Anchor { get; set; }
    public int Depth { get; set; }
}
public sealed class NativeRegion
{
    [JsonPropertyName("id")] public string Id { get; set; } = "";
    [JsonPropertyName("d")] public string D { get; set; } = "";
    [JsonPropertyName("label")][JsonIgnore(Condition=JsonIgnoreCondition.WhenWritingNull)] public double[]? Label { get; set; }
    [JsonPropertyName("strokeAngle")] public double Angle { get; set; }
    [JsonPropertyName("strokeWidth")] public double Width { get; set; }
    [JsonIgnore] public int Colour { get; set; }
    [JsonIgnore] public System.Windows.Media.Geometry? Geometry { get; set; }
    [JsonIgnore] public Vec PreviewAnchor { get; set; }
}
public sealed class Draft
{
    public int Side { get; set; }
    public byte[] Labels { get; set; } = [];
    public List<Swatch> Palette { get; set; } = [];
    public List<PatchOverride> Overrides { get; set; } = [];
    public List<NativeRegion> Regions { get; set; } = [];
    public List<Patch> Patches { get; set; } = [];
    public int[] PatchIds { get; set; } = [];
    public byte[] RegionIds { get; set; } = [];
    public Lab[] SourceLabs { get; set; } = [];
    public List<string> Warnings { get; set; } = [];
    public List<System.Windows.Media.Geometry> ColourOutlines { get; set; } = [];
    public Draft CopyForUndo()=>new(){Side=Side,Labels=(byte[])Labels.Clone(),Palette=Palette.Select(x=>x.Copy()).ToList(),Overrides=Overrides.Select(x=>x.Copy()).ToList(),SourceLabs=SourceLabs,Regions=Regions,Patches=Patches,PatchIds=PatchIds,ColourOutlines=ColourOutlines,RegionIds=RegionIds};
}
public readonly record struct Difficulty(int MaxColours,int MinPigments,int MaxPigments,int MaxPortions)
{
    // The editor uses the full schema=1 limits, independent of level number.
    public static Difficulty For(int number)=>new(50,2,5,30);
    public bool Allows(Recipe recipe,int number)=>recipe.Pigments.Length>=2 && recipe.Pigments.Length<=5 && recipe.Portions.Sum()<=30;

}
public sealed class ProjectFile
{
    public int Version { get; set; }=1;
    public string SourceName { get; set; }="";
    public byte[] ImagePng { get; set; }=[];
    public CropBox Crop { get; set; }=new(0,0,1);
    public CropBox? WorkCrop { get; set; }
    public EditorOptions? ActiveOptions { get; set; }
    public bool NeedsGenerate { get; set; }
    public EditorOptions Options { get; set; }=new();
    public int WorkSide { get; set; }
    public byte[] Labels { get; set; }=[];
    public List<Swatch> Palette { get; set; }=[];
    public List<PatchOverride> Overrides { get; set; }=[];
    public List<Recipe> ImportedRecipes { get; set; }=[];
}
