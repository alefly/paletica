using System.Text.Json.Nodes;
using System.Windows.Media;
using System.Windows.Media.Imaging;
namespace PaleticaStudio.Core;

// This path is shared by the catalogue window and regression tests.
public static class GitPreview
{
    public static BitmapSource Render(GitContentSession session,GitLevel level,int side=700)
    {
        var info=session.LevelData(level.Id);var bytes=session.Drawing(level);
        if(bytes.Length>32*1024*1024)throw new FormatException("Рисунок превышает 32 МиБ.");
        var drawing=JsonNode.Parse(bytes)!;
        var regions=JsonSerializer.Deserialize<List<NativeRegion>>(drawing["regions"]!.ToJsonString(),Storage.Json)!;
        var colours=(JsonArray)info["colors"]!;var shades=new List<Swatch>();
        for(int i=0;i<colours.Count;i++)
        {
            var c=colours[i]!;string hex=ColourScience.Normalise(c["target"]!.GetValue<string>());
            shades.Add(new(){Id=c["id"]!.GetValue<string>(),Recipe=new(hex,[],[],"Git",0)});
            var ids=((JsonArray)c["regions"]!).Select(v=>v!.GetValue<string>()).ToHashSet();
            foreach(var region in regions.Where(r=>ids.Contains(r.Id)))region.Colour=i;
        }
        var viewBox=((JsonArray)drawing["viewBox"]!).Select(v=>v!.GetValue<double>()).ToArray();
        if(viewBox.Length!=4||viewBox.Any(v=>!double.IsFinite(v))||viewBox[2]<=0||viewBox[3]<=0)throw new FormatException("Неверный viewBox рисунка.");
        foreach(var region in regions)
        {
            // Geometry.Parse can return a frozen StreamGeometry. Clone before setting Transform.
            var geometry=Geometry.Parse(region.D).CloneCurrentValue();
            var transform=new TransformGroup();
            transform.Children.Add(new TranslateTransform(-viewBox[0],-viewBox[1]));
            transform.Children.Add(new ScaleTransform(1000/viewBox[2],1000/viewBox[3]));
            geometry.Transform=transform;geometry.Freeze();region.Geometry=geometry;
        }
        return Storage.Render(new Draft{Palette=shades,Regions=regions},side);
    }
}
